// Package tiktok downloads TikTok videos and slideshows without watermark.
package tiktok

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/kakushindev/aether/links"
	"github.com/kakushindev/aether/media"
	"github.com/kakushindev/aether/services/ytdlp"
	"github.com/redis/go-redis/v9"
	"golang.org/x/time/rate"
)

// The signed media URLs in a response stay valid for a few hours.
const cacheTTL = time.Hour

type Client struct {
	http    *http.Client
	redis   *redis.Client
	ytdlp   *ytdlp.Client
	limiter *rate.Limiter
}

func New(httpClient *http.Client, redisClient *redis.Client, fallback *ytdlp.Client) *Client {
	return &Client{
		http:  httpClient,
		redis: redisClient,
		ytdlp: fallback,
		// tikwm rejects more than one request per second.
		limiter: rate.NewLimiter(rate.Every(1100*time.Millisecond), 1),
	}
}

type tikwmResponse struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

type tikwmPost struct {
	ID string `json:"id"`
	// Title is the full caption.
	Title string `json:"title"`
	// Play is the H.264 video. The HD variant is HEVC, which not every Discord client plays.
	Play         string   `json:"play"`
	Images       []string `json:"images"`
	Music        string   `json:"music"`
	PlayCount    int64    `json:"play_count"`
	DiggCount    int64    `json:"digg_count"`
	CommentCount int64    `json:"comment_count"`
	Author       struct {
		UniqueID string `json:"unique_id"`
	} `json:"author"`
}

// Fetch asks tikwm.com for the post and falls back to yt-dlp, which can't read slideshows.
func (c *Client) Fetch(ctx context.Context, link links.Link) (*media.Post, error) {
	if link.ID == "" {
		var err error
		if link, err = c.resolveShare(ctx, link); err != nil {
			return nil, err
		}
	}

	post, tikwmErr := c.fetchTikwm(ctx, link)
	if tikwmErr == nil {
		return post, nil
	}
	slog.Warn("tikwm failed, falling back to yt-dlp", slog.String("url", link.URL), slog.Any("err", tikwmErr))

	post, err := c.ytdlp.Fetch(ctx, link)
	if err != nil {
		return nil, errors.Join(tikwmErr, err)
	}
	return post, nil
}

func (c *Client) resolveShare(ctx context.Context, link links.Link) (links.Link, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link.URL, nil)
	if err != nil {
		return link, err
	}
	req.Header.Set("User-Agent", media.UserAgent)
	res, err := c.http.Do(req)
	if err != nil {
		return link, fmt.Errorf("resolving share link: %w", err)
	}
	res.Body.Close()

	resolved, ok := links.Parse(res.Request.URL.String())
	if !ok || resolved.ID == "" {
		return link, fmt.Errorf("share link leads to %s, which is not a post", res.Request.URL.Redacted())
	}
	return resolved, nil
}

func (c *Client) fetchTikwm(ctx context.Context, link links.Link) (*media.Post, error) {
	key := "tikwm:" + link.ID
	raw, err := c.redis.Get(ctx, key).Bytes()
	if err == nil {
		return c.parseTikwm(raw, link)
	}
	if !errors.Is(err, redis.Nil) {
		slog.Warn("failed to read tiktok cache", slog.Any("err", err))
	}

	if raw, err = c.requestTikwm(ctx, link); err != nil {
		return nil, err
	}
	post, err := c.parseTikwm(raw, link)
	if err != nil {
		return nil, err
	}
	if err := c.redis.Set(ctx, key, raw, cacheTTL).Err(); err != nil {
		slog.Warn("failed to cache tiktok post", slog.Any("err", err))
	}
	return post, nil
}

func (c *Client) requestTikwm(ctx context.Context, link links.Link) ([]byte, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.tikwm.com/api/?url="+url.QueryEscape(link.URL), nil)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tikwm answered %s", res.Status)
	}

	var body tikwmResponse
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("decoding tikwm response: %w", err)
	}
	if body.Code != 0 {
		return nil, fmt.Errorf("tikwm: %s", body.Msg)
	}
	return body.Data, nil
}

func (c *Client) parseTikwm(raw []byte, link links.Link) (*media.Post, error) {
	var data tikwmPost
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("decoding tikwm post: %w", err)
	}
	// tikwm answers with an unrelated video if it doesn't know the ID.
	if data.ID != link.ID {
		return nil, fmt.Errorf("tikwm returned post %q instead of %q", data.ID, link.ID)
	}

	profile := "https://www.tiktok.com/@" + data.Author.UniqueID
	link.Handle = data.Author.UniqueID
	link.URL = profile + "/video/" + data.ID
	post := &media.Post{
		Author:    "@" + data.Author.UniqueID,
		AuthorURL: profile,
		Caption:   data.Title,
		Likes:     data.DiggCount,
		Comments:  data.CommentCount,
		Views:     data.PlayCount,
	}
	if len(data.Images) > 0 {
		link.URL = profile + "/photo/" + data.ID
		for _, image := range data.Images {
			post.Items = append(post.Items, media.Item{Fetch: media.FromURL(c.http, image)})
		}
		if data.Music != "" {
			post.Audio = media.FromURL(c.http, data.Music)
		}
	} else if data.Play != "" {
		post.Items = []media.Item{{Fetch: c.video(link, data.Play)}}
	} else {
		return nil, errors.New("tikwm returned no media")
	}
	post.Link = link
	return post, nil
}

// video downloads the file tikwm found, or lets yt-dlp get the video if that fails.
func (c *Client) video(link links.Link, url string) media.Fetch {
	fromTikwm := media.FromURL(c.http, url)
	return func(ctx context.Context, base string, limit int64) (string, error) {
		path, tikwmErr := fromTikwm(ctx, base, limit)
		if tikwmErr == nil || ctx.Err() != nil {
			return path, tikwmErr
		}
		slog.Warn("tikwm download failed, falling back to yt-dlp", slog.String("url", link.URL), slog.Any("err", tikwmErr))

		post, err := c.ytdlp.Fetch(ctx, link)
		if err == nil {
			// yt-dlp would keep an incomplete file of the same name.
			path, err = post.Items[0].Fetch(ctx, base+"-ytdlp", limit)
		}
		if err != nil {
			return "", errors.Join(tikwmErr, err)
		}
		return path, nil
	}
}

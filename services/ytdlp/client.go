// Package ytdlp extracts and downloads posts through the yt-dlp executable.
package ytdlp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/kakushindev/aether/links"
	"github.com/kakushindev/aether/media"
)

type Client struct {
	bin  string
	http *http.Client
}

func New(bin string, httpClient *http.Client) *Client {
	return &Client{bin: bin, http: httpClient}
}

type info struct {
	Entries      []info `json:"entries"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	Channel      string `json:"channel"`
	Uploader     string `json:"uploader"`
	UploaderURL  string `json:"uploader_url"`
	LikeCount    int64  `json:"like_count"`
	CommentCount int64  `json:"comment_count"`
	ViewCount    int64  `json:"view_count"`
	Formats      []struct {
		// VCodec is "none" for audio and absent when yt-dlp doesn't know the codec.
		VCodec string `json:"vcodec"`
	} `json:"formats"`
	Thumbnails []struct {
		URL string `json:"url"`
	} `json:"thumbnails"`
}

func (i info) hasVideo() bool {
	for _, format := range i.Formats {
		if format.VCodec != "none" {
			return true
		}
	}
	return false
}

// Fetch extracts the post. Its videos are only downloaded once their Fetch is called.
func (c *Client) Fetch(ctx context.Context, link links.Link) (*media.Post, error) {
	// Photos have no formats, only thumbnails in full resolution.
	raw, err := c.run(ctx, "-J", "--ignore-no-formats-error", "--", link.URL)
	if err != nil {
		return nil, err
	}
	return c.parse(raw, link)
}

func (c *Client) parse(raw []byte, link links.Link) (*media.Post, error) {
	var data *info
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("decoding yt-dlp output: %w", err)
	}
	if data == nil {
		return nil, errors.New("yt-dlp found no post")
	}

	post := &media.Post{
		Link:     link,
		Caption:  data.Description,
		Likes:    data.LikeCount,
		Comments: data.CommentCount,
		Views:    data.ViewCount,
	}
	switch link.Platform {
	case links.Instagram:
		post.Author = "@" + data.Channel
		post.AuthorURL = "https://www.instagram.com/" + data.Channel + "/"
	case links.TikTok:
		post.Author = "@" + data.Uploader
		post.AuthorURL = "https://www.tiktok.com/@" + data.Uploader
	case links.YouTube:
		post.Author = data.Channel
		post.AuthorURL = data.UploaderURL
		post.Caption = data.Title
	}

	entries := data.Entries
	if len(entries) == 0 {
		entries = []info{*data}
	}
	for i, entry := range entries {
		switch {
		case entry.hasVideo():
			index := 0
			if len(data.Entries) > 0 {
				index = i + 1
			}
			post.Items = append(post.Items, media.Item{Fetch: c.video(raw, index)})
		case len(entry.Thumbnails) > 0 && link.Platform == links.Instagram:
			// Sorted from worst to best.
			best := entry.Thumbnails[len(entry.Thumbnails)-1].URL
			post.Items = append(post.Items, media.Item{Fetch: media.FromURL(c.http, best)})
		}
	}
	if len(post.Items) == 0 {
		return nil, errors.New("yt-dlp found no media in the post")
	}
	return post, nil
}

// video downloads the entry at the 1-based playlist index, or the post itself if index is 0.
func (c *Client) video(raw []byte, index int) media.Fetch {
	return func(ctx context.Context, base string, limit int64) (string, error) {
		infoFile := base + ".info.json"
		if err := os.WriteFile(infoFile, raw, 0o600); err != nil {
			return "", err
		}

		size := strconv.FormatInt(limit, 10)
		args := []string{
			"--load-info-json", infoFile,
			"-f", "bv*[filesize<?" + size + "]+ba/b[filesize<?" + size + "]/bv*+ba/b",
			// Discord clients can't all play HEVC, VP9 and AV1.
			"-S", "vcodec:h264,res,acodec:aac",
			"--merge-output-format", "mp4",
			"--max-filesize", size,
			"--no-simulate", "--print", "after_move:filepath",
			"-o", base + ".%(ext)s",
		}
		if index > 0 {
			args = append(args, "--playlist-items", strconv.Itoa(index))
		}

		out, err := c.run(ctx, args...)
		if err != nil {
			return "", err
		}
		path := strings.TrimSpace(string(out))
		if path == "" {
			// yt-dlp succeeds without a file if --max-filesize was exceeded.
			return "", media.ErrTooLarge
		}
		stat, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			return "", media.ErrTooLarge
		}
		if err != nil {
			return "", err
		}
		if stat.Size() > limit {
			return "", media.ErrTooLarge
		}
		return path, nil
	}
}

func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, c.bin, append([]string{"-q", "--no-warnings", "--no-progress"}, args...)...)
	// ffmpeg inherits the pipes and may outlive a cancelled yt-dlp.
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("yt-dlp: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

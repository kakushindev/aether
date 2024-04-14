package instagram

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/dlclark/regexp2"
	"github.com/go-resty/resty/v2"
	. "github.com/icza/gox/gox"
	"github.com/kakushindev/aether/response"
	"github.com/kakushindev/aether/utils"
	"github.com/redis/go-redis/v9"
	"go.openly.dev/pointy"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

var UrlPattern = regexp2.MustCompile(`^(?:http:\/\/|https:\/\/|)(?:www\.|m\.|)instagram\.com\/(?:reel|reels|p)\/([A-Za-z0-9-_\.]+)(?:\/|)`, 0)

type Client interface {
	// ResolvePost resolves the given post id and returns the raw data
	ResolvePost(id string) (*RawResponse, error)
	// ResolvePostId resolves the given url and returns the post id
	ResolvePostId(url string) (string, error)
	// ParseRawPost parses the given raw data and returns the parsed data
	ParseRawPost(raw RawResponse) *ParsedData
	// IsInstagramPost checks if the given url is an Instagram post
	IsInstagramPost(url string) bool
	// FetchPost fetches the post data from the given url (from cache if available)
	FetchPost(id string) (*ParsedData, error)
	// CachePost caches the given post
	CachePost(data ParsedData) error
	// CachedPost returns the cached post
	CachedPost(id string) (*ParsedData, error)
	// ToReadableMessage formats the media content to readable message
	ToReadableMessage(opts ToReadableMessageOpts) *discord.MessageCreateBuilder
	// CreatePaginationComponents creates the pagination components
	CreatePaginationComponents(authorId string, currentPage int, postId string) discord.ActionRowComponent
}

type instagramClient struct {
	client *resty.Client
	redis  *redis.Client
}

func (i *instagramClient) CreatePaginationComponents(authorId string, currentPage int, postId string) discord.ActionRowComponent {
	return discord.NewActionRow().AddComponents(
		discord.NewSecondaryButton("", fmt.Sprintf("/ig_dwnldr/%s/%s/%s/%d", authorId, "prev", postId, currentPage)).
			WithEmoji(discord.ComponentEmoji{Name: "⏮️"}),
		discord.NewDangerButton("", fmt.Sprintf("/ig_dwnldr/%s/%s/%s/%d", authorId, "delete", postId, currentPage)).
			WithEmoji(discord.ComponentEmoji{Name: "🗑️"}),
		discord.NewSecondaryButton("", fmt.Sprintf("/ig_dwnldr/%s/%s/%s/%d", authorId, "next", postId, currentPage)).
			WithEmoji(discord.ComponentEmoji{Name: "⏭️"}),
	)
}
func (i *instagramClient) ResolvePost(id string) (raw *RawResponse, err error) {
	rawCookies := strings.Join(i.redis.SMembers(context.Background(), "instagram:cookies").Val(), ";")
	rawRequest := fmt.Sprintf("GET / HTTP/1.0\r\nCookie: %s\r\n\r\n", rawCookies)
	newReq, err := http.ReadRequest(bufio.NewReader(strings.NewReader(rawRequest)))
	wwwClaim := i.redis.Get(context.Background(), "instagram:www-claim").Val()
	headers := map[string]string{
		"Accept":                    "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.9",
		"Accept-Language":           "en-US,en;q=0.9,en;q=0.8",
		"accept-encoding":           "gzip, deflate, br",
		"Referer":                   fmt.Sprintf("https://www.instagram.com/p/%s/", id),
		"Sec-Fetch-Mode":            "cors",
		"Sec-Fetch-Dest":            "empty",
		"Sec-Fetch-Site":            "same-origin",
		"upgrade-insecure-requests": "1",
		"x-requested-with":          "XMLHttpRequest",
		"Connection":                "close",
		"X-Ig-App-Id":               "936619743392459",
		"X-Asbd-Id":                 "129477",
		"User-Agent":                "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/118.0.0.0 Safari/537.36",
	}

	if wwwClaim != "" {
		headers["x-ig-www-claim"] = wwwClaim
	}

	if csrfCookie, err := newReq.Cookie("csrftoken"); err == nil {
		headers["x-csrftoken"] = csrfCookie.Value
	}

	response, err := i.client.R().
		SetHeaders(headers).
		SetCookies(newReq.Cookies()).
		SetResult(&RawResponse{}).
		SetQueryParams(map[string]string{
			"query_hash": "b3055c01b4b222b8a47dc12b090e4e64",
			"variables":  fmt.Sprintf(`{"shortcode": "%s", "child_comment_count": 3, "fetch_comment_count": 40, "has_threaded_comments": true, "parent_comment_count": 24}`, id),
		}).
		Get("https://www.instagram.com/graphql/query/")

	if err != nil {
		return
	}

	if response.StatusCode() != 200 {
		return nil, errors.New(fmt.Sprintf("received non-200 status code: %d", response.StatusCode()))
	}

	if response.Cookies() != nil {
		cookies := response.Cookies()
		for _, cookie := range cookies {
			// Set cookies in sets
			i.redis.SAdd(context.Background(), "instagram:cookies", cookie.String())
		}
	}

	if wwwClaim := response.Header().Get("X-Ig-Set-Www-Claim"); wwwClaim != "" {
		i.redis.Set(context.Background(), "instagram:www-claim", wwwClaim, time.Hour*24)
	}

	raw = response.Result().(*RawResponse)
	return
}

func getPostPatternResult(url string) []regexp2.Group {
	if match, err := UrlPattern.FindStringMatch(url); err == nil && match != nil {
		return match.Groups()
	}
	return []regexp2.Group{}
}

func (i *instagramClient) ResolvePostId(url string) (string, error) {
	if postPatternRes := getPostPatternResult(url); len(postPatternRes) > 0 {
		return postPatternRes[1].String(), nil
	}

	return "", errors.New("failed to resolve post id")
}

func (i *instagramClient) ParseRawPost(raw RawResponse) *ParsedData {
	mediaData := raw.Data.ShortcodeMedia
	isReels := mediaData.Typename == "GraphVideo" && mediaData.IsVideo
	url := fmt.Sprintf("https://www.instagram.com/%s/%s", IfString(isReels, "reel", "p"), mediaData.Shortcode)
	var media []Media

	switch mediaData.Typename {
	case "GraphImage":
		media = append(media, Media{
			IsVideo: false,
			Url:     mediaData.DisplayResources[len(mediaData.DisplayResources)-1].Src,
		})
		break

	case "GraphVideo":
		media = append(media, Media{
			IsVideo: true,
			Url:     mediaData.VideoUrl,
		})
		break

	case "GraphSidecar":
		for _, edge := range mediaData.EdgeSidecarToChildren.Edges {
			if edge.Node.DisplayResources == nil {
				continue
			}

			media = append(media, Media{
				IsVideo: edge.Node.IsVideo,
				Url:     IfString(edge.Node.IsVideo, edge.Node.VideoUrl, (*edge.Node.DisplayResources)[len(*edge.Node.DisplayResources)-1].Src),
			})
		}
		break

	default:
		slog.Warn("unsupported instagram media", slog.Any("typename", mediaData.Typename))
	}

	playCount := 0
	viewCount := 0

	if mediaData.Typename == "GraphVideo" {
		playCount = *mediaData.VideoPlayCount
		viewCount = *mediaData.VideoViewCount
	}

	return &ParsedData{
		Id:           raw.Data.ShortcodeMedia.Shortcode,
		Url:          url,
		Caption:      IfString(len(mediaData.EdgeMediaToCaption.Edges) > 0, mediaData.EdgeMediaToCaption.Edges[0].Node.Text, ""),
		Media:        media,
		PlayCount:    pointy.Int(playCount),
		ViewCount:    pointy.Int(viewCount),
		CommentCount: mediaData.EdgeMediaToComment.Count,
		LikeCount:    mediaData.EdgeMediaPreviewLike.Count,
		Owner:        mediaData.Owner,
	}
}

func (i *instagramClient) IsInstagramPost(url string) bool {
	id, err := i.ResolvePostId(url)
	return err == nil && id != ""
}

func (i *instagramClient) FetchPost(id string) (*ParsedData, error) {
	if cachedData, err := i.CachedPost(id); err == nil && cachedData != nil {
		return cachedData, nil
	}

	rawData, err := i.ResolvePost(id)
	if err != nil {
		return nil, err
	}

	parsedData := i.ParseRawPost(*rawData)
	if err := i.CachePost(*parsedData); err != nil {
		slog.Error("failed to cache instagram post", slog.Any("error", err))
		return nil, err
	}

	return parsedData, nil
}

func (i *instagramClient) CachePost(data ParsedData) error {
	if i.redis.Exists(context.Background(), i.redisKey(data.Id)).Val() == 1 {
		return nil
	}

	if jsonData, err := json.Marshal(data); err == nil {
		return i.redis.Set(context.Background(), i.redisKey(data.Id), string(jsonData), time.Hour*24).Err()
	}

	return nil
}

func (i *instagramClient) CachedPost(id string) (*ParsedData, error) {
	if data, err := i.redis.Get(context.Background(), i.redisKey(id)).Result(); err == nil {
		if data == "" {
			return nil, nil
		}

		var parsedData ParsedData
		if err := json.Unmarshal([]byte(data), &parsedData); err == nil {
			return &parsedData, nil
		}
	}

	return nil, errors.New("failed to parse cached data")
}

func (i *instagramClient) ToReadableMessage(opts ToReadableMessageOpts) *discord.MessageCreateBuilder {
	data := opts.Data
	var baseMessage = discord.NewMessageCreateBuilder().
		SetMessageReferenceByID(opts.MessageReference).
		SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{opts.Author.ID}})

	caption := utils.EscapeMarkdown(data.Caption, utils.EscapeMarkdownOptions{
		Bold:              true,
		BulletedList:      true,
		CodeBlock:         true,
		CodeBlockContent:  false,
		Escape:            true,
		Heading:           true,
		InlineCode:        true,
		InlineCodeContent: false,
		Italic:            true,
		MaskedLink:        true,
		NumberedList:      true,
		Spoiler:           true,
		Strikethrough:     true,
		Underline:         true,
	})

	var embed = response.CreateEmbed(response.ColorDiscordDark, nil, nil).
		SetTitlef("**@%s**", data.Owner.Username).
		SetURL(data.Url).
		SetDescription(caption).
		SetAuthorIcon(data.Owner.ProfilePicURL)
	var paginationMessage = ""

	if opts.CurrentPage != nil && opts.TotalPages != nil {
		paginationMessage = fmt.Sprintf(" (Page %d of %d)", *opts.CurrentPage+1, *opts.TotalPages)
		embed.SetFooterTextf("Page %d of %d", *opts.CurrentPage+1, *opts.TotalPages)
	}

	if opts.AttachmentUrl != nil && opts.AppendFilesOnEmbed != nil && *opts.AppendFilesOnEmbed {
		embed.SetImage(*opts.AttachmentUrl)
	}

	if opts.AttachmentUrl == nil && opts.Files != nil {
		return baseMessage.
			SetFiles(*opts.Files...).
			SetContentf("**Requested by %s**", opts.Author.Mention()).
			AddEmbeds(
				embed.Build())
	}

	if opts.AppendFilesOnEmbed != nil && *opts.AppendFilesOnEmbed {
		return baseMessage.
			SetContentf("**Requested by %s**", opts.Author.Mention()).
			AddEmbeds(
				embed.Build())
	}

	return baseMessage.
		SetContentf("**Requested by %s**\n"+
			"### **[@%s%s](<%s>)**\n"+
			"> %s\n"+
			"%s",
			opts.Author.Mention(),
			data.Owner.Username,
			paginationMessage,
			data.Url,
			caption,
			*opts.AttachmentUrl,
		)
}

func (i *instagramClient) redisKey(id string) string {
	return fmt.Sprintf("instagram:%s", id)
}

func NewService(client *resty.Client, redis *redis.Client) Client {
	return &instagramClient{client, redis}
}

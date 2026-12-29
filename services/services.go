package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os/exec"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/disgo/webhook"
	"github.com/disgoorg/snowflake/v2"
	"github.com/kakushindev/aether/config"
	"github.com/kakushindev/aether/links"
	"github.com/kakushindev/aether/media"
	"github.com/kakushindev/aether/services/tiktok"
	"github.com/kakushindev/aether/services/twitter"
	"github.com/kakushindev/aether/services/ytdlp"
	"github.com/redis/go-redis/v9"
)

const mib = 1024 * 1024

// UploadLimit is the file size bots may upload to a guild with the given boost level.
func UploadLimit(tier discord.PremiumTier) int64 {
	switch tier {
	case discord.PremiumTier2:
		return 50 * mib
	case discord.PremiumTier3:
		return 100 * mib
	default:
		return 20 * mib
	}
}

type Services struct {
	Twitter *twitter.Client

	tiktok  *tiktok.Client
	ytdlp   *ytdlp.Client
	webhook *webhook.Client
}

func New(conf config.Config, redisClient *redis.Client) (*Services, error) {
	if _, err := exec.LookPath(conf.YtDlpPath); err != nil {
		slog.Warn("yt-dlp is missing, only TikTok downloads will work", slog.Any("err", err))
	}

	httpClient := &http.Client{}
	yt := ytdlp.New(conf.YtDlpPath, httpClient)
	s := &Services{
		Twitter: twitter.New(httpClient),
		tiktok:  tiktok.New(httpClient, redisClient, yt),
		ytdlp:   yt,
	}

	if hook := conf.BoostedServerWebhook; hook.ID != "" && hook.Token != "" {
		id, err := snowflake.Parse(hook.ID)
		if err != nil {
			return nil, fmt.Errorf("parsing BOOSTED_SERVER_WEBHOOK_ID: %w", err)
		}
		s.webhook = webhook.New(id, hook.Token)
	}
	return s, nil
}

// Fetch looks up a post. Its media is only downloaded on demand.
func (s *Services) Fetch(ctx context.Context, link links.Link) (*media.Post, error) {
	if link.Platform == links.TikTok {
		return s.tiktok.Fetch(ctx, link)
	}
	return s.ytdlp.Fetch(ctx, link)
}

// HostingLimit is the file size Host accepts, 0 if there is no boosted server.
func (s *Services) HostingLimit() int64 {
	if s.webhook == nil {
		return 0
	}
	return UploadLimit(discord.PremiumTier3)
}

// Host uploads a file to the boosted server and returns its URL.
func (s *Services) Host(ctx context.Context, file *discord.File, requester snowflake.ID) (string, error) {
	message, err := s.webhook.CreateMessage(
		discord.NewWebhookMessageCreate().
			WithFiles(file).
			WithContentf("Requested by `%s`", requester),
		rest.CreateWebhookMessageParams{Wait: true},
		rest.WithCtx(ctx),
	)
	if err != nil {
		return "", err
	}
	if len(message.Attachments) == 0 {
		return "", errors.New("webhook message has no attachment")
	}
	return message.Attachments[0].URL, nil
}

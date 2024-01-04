package services

import (
	"errors"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/webhook"
	"github.com/disgoorg/snowflake/v2"
	"github.com/go-resty/resty/v2"
	"github.com/kakushindev/aether/config"
	"github.com/kakushindev/aether/services/tiktok"
)

var fileSizeLimit = []int64{
	(25 * 1024 * 1024) - 1000,  // Tier 0
	(25 * 1024 * 1024) - 1000,  // Tier 1
	(50 * 1024 * 1024) - 1000,  // Tier 2
	(100 * 1024 * 1024) - 1000, // Tier 3
}

type Services interface {
	GetTikTokClient() tiktok.Client
	DownloadMedia(url string) (*resty.Response, error)
	SendMediaToWebhook(file *discord.File, guild discord.Guild, author discord.User) (*discord.Message, error)
	IsMediaTooLarge(guild discord.Guild, file *resty.Response) bool
}

type services struct {
	httpClient     *resty.Client
	tiktokClient   tiktok.Client
	boostedWebhook *config.BoostedServerWebhook
}

func (s services) IsMediaTooLarge(guild discord.Guild, file *resty.Response) bool {
	return file.Size() > fileSizeLimit[guild.PremiumTier]
}

func (s services) SendMediaToWebhook(file *discord.File, guild discord.Guild, author discord.User) (msg *discord.Message, err error) {
	if s.boostedWebhook == nil || s.boostedWebhook.Token == "" || s.boostedWebhook.ID == "" {
		return nil, errors.New("no boosted server webhook found")
	}

	hook := webhook.New(snowflake.MustParse(s.boostedWebhook.ID), s.boostedWebhook.Token)
	message, err := hook.CreateMessage(discord.NewWebhookMessageCreateBuilder().
		SetFiles(file).
		SetContentf("Requested by **%s** **[`%s`]** on **%s** **[`%s`]**", author.Username, author.ID.String(), guild.Name, guild.ID.String()).
		Build())

	if err != nil {
		return nil, err
	}

	return message, nil
}

func (s services) DownloadMedia(url string) (*resty.Response, error) {
	return s.httpClient.R().Get(url)
}

func (s services) GetTikTokClient() tiktok.Client {
	return s.tiktokClient
}

func NewServices(resty *resty.Client, webhook *config.BoostedServerWebhook) Services {
	return &services{
		httpClient:     resty,
		tiktokClient:   tiktok.NewTikTokService(resty),
		boostedWebhook: webhook,
	}
}

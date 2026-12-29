package client

import (
	"context"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/handler/middleware"
	"github.com/kakushindev/aether/config"
	"github.com/kakushindev/aether/response"
	"github.com/kakushindev/aether/services"
	"github.com/redis/go-redis/v9"
)

type clientImpl struct {
	instance *bot.Client
	config   config.Config
	handler  *handler.Mux
	services *services.Services
}

func (c *clientImpl) GetInstance() *bot.Client {
	return c.instance
}

func (c *clientImpl) GetConfig() config.Config {
	return c.config
}

func (c *clientImpl) GetHandler() *handler.Mux {
	return c.handler
}

func (c *clientImpl) GetServices() *services.Services {
	return c.services
}

func (c *clientImpl) Start(ctx context.Context) error {
	return c.instance.OpenGateway(ctx)
}

func (c *clientImpl) SyncCommands(cmds []discord.ApplicationCommandCreate) error {
	return handler.SyncCommands(c.instance, cmds, nil)
}

func NewClient() (Client, error) {
	conf, err := config.NewConfig()
	if err != nil {
		return nil, err
	}

	svc, err := services.New(conf, redis.NewClient(&redis.Options{
		Addr:     conf.RedisConfig.Addr,
		Username: conf.RedisConfig.Username,
		Password: conf.RedisConfig.Password,
		DB:       conf.RedisConfig.DB,
	}))
	if err != nil {
		return nil, err
	}

	h := handler.New()
	// Downloads take long, handling them inline would block all other events.
	h.Use(middleware.Go)

	instance, err := disgo.New(
		conf.DiscordToken,
		bot.WithCacheConfigOpts(
			cache.WithCaches(cache.FlagGuilds, cache.FlagChannels, cache.FlagRoles, cache.FlagMembers),
		),
		bot.WithGatewayConfigOpts(
			gateway.WithIntents(
				gateway.IntentGuilds,
				gateway.IntentGuildMessages,
				gateway.IntentMessageContent,
			),
			gateway.WithPresenceOpts(
				gateway.WithWatchingActivity(response.Presence),
			),
		),
		bot.WithEventListeners(h),
	)
	if err != nil {
		return nil, err
	}

	return &clientImpl{instance: instance, config: conf, handler: h, services: svc}, nil
}

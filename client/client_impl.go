package client

import (
	"context"
	"github.com/redis/go-redis/v9"
	"log/slog"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/handler/middleware"
	"github.com/go-resty/resty/v2"
	"github.com/kakushindev/aether/config"
	"github.com/kakushindev/aether/services"
	"go.openly.dev/pointy"
)

func (c clientImpl) GetInstance() bot.Client {
	return c.instance
}

func (c clientImpl) GetConfig() config.Config {
	return c.config
}

func (c clientImpl) GetHandler() *handler.Mux {
	return c.handler
}

func (c clientImpl) GetServices() services.Services {
	return c.services
}

func (c clientImpl) Redis() *redis.Client { return c.redis }

func (c clientImpl) Start(context context.Context) (err error) {
	if c.started != nil {
		panic("this function is meant to be called once!")
	}

	c.started = pointy.Bool(true)

	c.GetHandler().Use(middleware.Logger)
	c.GetInstance().AddEventListeners(c.GetHandler())

	if err = c.GetInstance().OpenGateway(context); err != nil {
		slog.Error("error while connecting to gateway", slog.Any("err", err))
	}

	return
}

func (c clientImpl) SyncCommands(cmds []discord.ApplicationCommandCreate) (err error) {
	return handler.SyncCommands(c.instance, cmds, nil)
}

func NewClient() (client Client, err error) {
	conf, err := config.NewConfig()

	if err != nil {
		return
	}

	h := handler.New()

	botClient, err := disgo.New(
		conf.DiscordToken,
		bot.WithCacheConfigOpts(
			cache.WithCaches(cache.FlagGuilds, cache.FlagChannels, cache.FlagRoles, cache.FlagMembers),
		),
		bot.WithDefaultGateway(),
		bot.WithGatewayConfigOpts(
			gateway.WithIntents(
				gateway.IntentsGuild,
				gateway.IntentGuildMessages,
				gateway.IntentMessageContent,
			),
			gateway.WithPresenceOpts(
				gateway.WithWatchingActivity("your links"),
			),
		),
	)

	if err != nil {
		return
	}

	var redisClient = redis.NewClient(&redis.Options{
		Addr:     conf.RedisConfig.Addr,
		Username: conf.RedisConfig.Username,
		Password: conf.RedisConfig.Password,
		DB:       conf.RedisConfig.DB,
	})

	client = &clientImpl{
		instance: botClient,
		config:   conf,
		handler:  h,
		services: services.NewServices(resty.New(), &conf.BoostedServerWebhook, redisClient),
		redis:    redisClient,
	}

	return
}

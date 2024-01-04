package client

import (
	"context"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/kakushindev/aether/config"
	"github.com/kakushindev/aether/services"
)

type Client interface {
	GetInstance() bot.Client
	GetConfig() config.Config
	GetHandler() *handler.Mux
	GetServices() services.Services
	Start(context context.Context) error
	SyncCommands(cmd []discord.ApplicationCommandCreate) error
}

type clientImpl struct {
	instance bot.Client
	config   config.Config
	handler  *handler.Mux
	services services.Services
	started  *bool
}

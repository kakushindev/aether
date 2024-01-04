package client

import (
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/handler"
	"github.com/kakushindev/aether/config"
	"github.com/kakushindev/aether/services"
)

type Client interface {
	GetInstance() bot.Client
	GetConfig() config.Config
	GetHandler() *handler.Mux
	GetServices() services.Services
	handleMessageCreate(event *events.MessageCreate)
}

type clientImpl struct {
	instance  bot.Client
	config    config.Config
	handler   *handler.Mux
	services  services.Services
	userQueue map[string]bool
}

package cmd

import (
	"context"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/handler/middleware"
	"github.com/kakushindev/aether/category"
	"github.com/kakushindev/aether/client"
	"github.com/kakushindev/aether/commands/downloader"
	"github.com/kakushindev/aether/commands/general"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

func Run() {
	c, err := client.NewClient()

	if err != nil {
		slog.Error("Failed to create client: %s", err.Error())
		return
	}

	// Register all categories
	category.RegisterCategory(general.NewGeneralCategory(c))
	category.RegisterCategory(downloader.NewDownloaderCategory(c))

	// Register all routers
	for _, category := range category.Categories {
		for _, command := range *category.Commands() {
			command.OverrideRouter(c.GetHandler())
		}
	}

	// Register logger middleware
	c.GetHandler().Use(middleware.Logger)

	// Finally, add the listeners
	c.GetInstance().AddEventListeners(c.GetHandler())

	// Map commands to register
	var cmds []discord.ApplicationCommandCreate
	for _, c := range category.Categories {
		for _, command := range *c.Commands() {
			cmds = append(cmds, command.Meta())
		}
	}

	err = handler.SyncCommands(c.GetInstance(), cmds, nil)

	if err != nil {
		return
	}

	// Close the gateway when the program is exited
	defer c.GetInstance().Close(context.TODO())

	// Open the gateway
	if err = c.GetInstance().OpenGateway(context.TODO()); err != nil {
		slog.Error("error while connecting to gateway", slog.Any("err", err))
	}

	slog.Info("Bot is now running. Press CTRL-C to exit.")
	s := make(chan os.Signal, 1)
	signal.Notify(s, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-s

}

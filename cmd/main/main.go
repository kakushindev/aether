package cmd

import (
	"context"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/kakushindev/aether/client"
	"github.com/kakushindev/aether/commands"
	"github.com/kakushindev/aether/commands/downloader"
	"github.com/kakushindev/aether/commands/general"
	"github.com/kakushindev/aether/listeners"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

func Run() {
	// l := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
	//	Level: slog.LevelDebug,
	// }))
	// slog.SetDefault(l)

	c, err := client.NewClient()

	if err != nil {
		slog.Error("failed to initialize client", slog.Any("error", err))
		return
	}

	// Register all categories
	commands.RegisterCategory(general.NewGeneralCategory(c))
	commands.RegisterCategory(downloader.NewDownloaderCategory(c))

	// Register all listeners
	messages := listeners.NewMessages(c)
	c.GetInstance().AddEventListeners(
		bot.NewListenerFunc(messages.OnCreate),
		bot.NewListenerFunc(messages.OnUpdate),
		bot.NewListenerFunc(listeners.NewReady(c).OnEvent),
	)

	// Register all routers
	var cmds []discord.ApplicationCommandCreate
	for _, category := range commands.Categories {
		for _, command := range *category.Commands() {
			command.OverrideRouter(c.GetHandler())
			cmds = append(cmds, command.Meta())
		}
	}

	if err = c.SyncCommands(cmds); err != nil {
		slog.Error("failed to synchronize commands", slog.Any("error", err))
		return
	}

	// Close the gateway when the program is exited
	defer c.GetInstance().Close(context.TODO())

	err = c.Start(context.TODO())
	if err != nil {
		slog.Error("failed to start the client", slog.Any("error", err))
		return
	}

	slog.Info("Bot is now running. Waiting for signal to exit...")
	s := make(chan os.Signal, 1)
	signal.Notify(s, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-s
}

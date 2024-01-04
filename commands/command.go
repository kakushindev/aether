package commands

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
)

type Command interface {
	Meta() discord.SlashCommandCreate
	OverrideRouter(h *handler.Mux)
}

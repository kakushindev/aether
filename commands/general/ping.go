package general

import (
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/kakushindev/aether/client"
	"github.com/kakushindev/aether/commands"
	"github.com/kakushindev/aether/response"
)

type pingCommand struct {
	client client.Client
}

func NewPingCommand(client client.Client) commands.Command {
	return &pingCommand{client}
}

func (c *pingCommand) Meta() discord.SlashCommandCreate {
	return discord.SlashCommandCreate{
		Name:        "ping",
		Description: response.PingDescription,
	}
}

func (c *pingCommand) OverrideRouter(h *handler.Mux) {
	h.Command("/ping", c.executePing)
}

func (c *pingCommand) executePing(event *handler.CommandEvent) error {
	start := time.Now()
	if err := event.DeferCreateMessage(false); err != nil {
		return err
	}
	_, err := event.UpdateInteractionResponse(discord.NewMessageUpdateV2(response.Pong(time.Since(start), c.client.GetInstance().Gateway.Latency())))
	return err
}

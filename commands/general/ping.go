package general

import (
	"fmt"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/kakushindev/aether/client"
	"github.com/kakushindev/aether/commands"
	"github.com/kakushindev/aether/response"
	"go.openly.dev/pointy"
	"time"
)

type pingCommand struct {
	client client.Client
}

func (c *pingCommand) Meta() discord.SlashCommandCreate {
	return discord.SlashCommandCreate{
		Name:        "ping",
		Description: "Check the bot's latency",
	}
}

func (c *pingCommand) OverrideRouter(h *handler.Mux) {
	h.Command("/ping", c.executePing)
}

func (c *pingCommand) executePing(event *handler.CommandEvent) (err error) {
	start := time.Now()
	if err = event.CreateMessage(discord.MessageCreate{Content: "🏓 Pong!"}); err != nil {
		return
	}

	selfUser, _ := c.client.GetInstance().Caches().SelfUser()

	embed := response.CreateEmbed(response.ColorInfo, nil, nil).
		AddField("📶 API Latency", fmt.Sprintf("**`%v`ms**", time.Now().Sub(start).Milliseconds()), true).
		AddField("🌐 WebSocket Latency", fmt.Sprintf("**`%v`ms**", c.client.GetInstance().Gateway().Latency().Milliseconds()), true).
		SetAuthor("🏓 PONG!", "", *selfUser.AvatarURL(discord.WithSize(4096), discord.WithFormat(discord.FileFormatPNG))).
		SetTimestamp(time.Now())

	_, err = event.UpdateInteractionResponse(
		discord.MessageUpdate{
			Content: pointy.String(""),
			Embeds:  &[]discord.Embed{embed.Build()},
		})

	return err
}

func NewPingCommand(client client.Client) commands.Command {
	return &pingCommand{client}
}

package downloader

import (
	"context"
	"log/slog"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/kakushindev/aether/client"
	"github.com/kakushindev/aether/commands"
	"github.com/kakushindev/aether/delivery"
	"github.com/kakushindev/aether/links"
	"github.com/kakushindev/aether/response"
)

type downloadCommand struct {
	client client.Client
}

func NewDownloadCommand(client client.Client) commands.Command {
	return &downloadCommand{client}
}

func (c *downloadCommand) Meta() discord.SlashCommandCreate {
	return discord.SlashCommandCreate{
		Name:        "download",
		Description: response.DownloadDescription,
		Options: []discord.ApplicationCommandOption{
			discord.ApplicationCommandOptionSubCommand{
				Name:        "tiktok",
				Description: response.TikTokDescription,
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionString{
						Name:        "url",
						Description: response.TikTokURL,
						Required:    true,
					},
				},
			},
			discord.ApplicationCommandOptionSubCommand{
				Name:        "ytshorts",
				Description: response.ShortsDescription,
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionString{
						Name:        "url",
						Description: response.ShortsURL,
						Required:    true,
					},
				},
			},
		},
	}
}

func (c *downloadCommand) OverrideRouter(h *handler.Mux) {
	h.Route("/download", func(r handler.Router) {
		r.Command("/tiktok", c.download(links.TikTok))
		r.Command("/ytshorts", c.download(links.YouTube))
	})
	h.Component(delivery.PageRoute, c.turnPage)
	h.Component(delivery.DeleteRoute, c.delete)
}

func (c *downloadCommand) download(platform links.Platform) handler.CommandHandler {
	return func(event *handler.CommandEvent) error {
		link, ok := links.Parse(event.SlashCommandInteractionData().String("url"))
		if !ok || link.Platform != platform {
			return event.CreateMessage(discord.NewMessageCreateV2(response.UnknownLink(platform)).
				WithEphemeral(true))
		}
		if err := event.DeferCreateMessage(false); err != nil {
			return err
		}

		ctx, cancel := context.WithTimeout(event.Ctx, delivery.Timeout)
		defer cancel()
		message, err := delivery.Build(ctx, c.client.GetServices(), delivery.Request{
			Link:      link,
			Requester: event.User().ID,
			Limit:     int64(event.AttachmentSizeLimit()),
		})
		if err != nil {
			slog.Error("failed to download post", slog.String("url", link.URL), slog.Any("err", err))
			_, err = event.UpdateInteractionResponse(discord.NewMessageUpdateV2(delivery.ErrorNotice(link, err)))
			return err
		}
		defer message.Close()
		_, err = event.UpdateInteractionResponse(discord.NewMessageUpdateV2(message.Container).WithFiles(message.Files...))
		return err
	}
}

func (c *downloadCommand) turnPage(event *handler.ComponentEvent) error {
	request, err := delivery.ParsePage(event.Vars)
	if err != nil {
		return err
	}
	if event.User().ID != request.Requester {
		return refuse(event)
	}
	if err := event.DeferUpdateMessage(); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(event.Ctx, delivery.Timeout)
	defer cancel()
	request.Limit = int64(event.AttachmentSizeLimit())
	message, err := delivery.Build(ctx, c.client.GetServices(), request)
	if err != nil {
		slog.Error("failed to turn page", slog.String("url", request.Link.URL), slog.Any("err", err))
		_, err = event.CreateFollowupMessage(discord.NewMessageCreateV2(delivery.ErrorNotice(request.Link, err)).WithEphemeral(true))
		return err
	}
	defer message.Close()

	update := discord.NewMessageUpdateV2(message.Container).WithFiles(message.Files...)
	// Only the new files are kept.
	update.Attachments = &[]discord.AttachmentUpdate{}
	_, err = event.UpdateInteractionResponse(update)
	return err
}

func (c *downloadCommand) delete(event *handler.ComponentEvent) error {
	if event.User().ID.String() != event.Vars["author"] {
		return refuse(event)
	}
	if err := event.DeferUpdateMessage(); err != nil {
		return err
	}
	return event.DeleteInteractionResponse()
}

func refuse(event *handler.ComponentEvent) error {
	return event.CreateMessage(discord.NewMessageCreateV2(response.NotYours()).
		WithEphemeral(true))
}

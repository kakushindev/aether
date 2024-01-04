package downloader

import (
	"bytes"
	"fmt"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/kakushindev/aether/client"
	"github.com/kakushindev/aether/commands"
	"github.com/kakushindev/aether/response"
	"github.com/kakushindev/aether/utils"
	"go.openly.dev/pointy"
	"io"
	url2 "net/url"
	"strconv"
)

type downloadCommand struct {
	client client.Client
}

func (c *downloadCommand) Meta() discord.SlashCommandCreate {
	return discord.SlashCommandCreate{
		Name:        "download",
		Description: "Download and send supported media",
		Options: []discord.ApplicationCommandOption{
			discord.ApplicationCommandOptionSubCommand{
				Name:        "tiktok",
				Description: "Download a TikTok video",
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionString{
						Name:        "url",
						Description: "The URL of the TikTok video",
						Required:    true,
					},
				},
			},
			discord.ApplicationCommandOptionSubCommand{
				Name:        "ytshorts",
				Description: "Download a YouTube Shorts video",
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionString{
						Name:        "url",
						Description: "The URL of the YouTube Shorts video",
						Required:    true,
					},
				},
			},
		},
	}
}

func (c *downloadCommand) OverrideRouter(h *handler.Mux) {
	h.Route("/download", func(r handler.Router) {
		r.Command("/tiktok", c.executeTikTok)
		r.Command("/ytshorts", c.executeYtShorts)
	})
}

func (c *downloadCommand) ExecuteSlash(event *handler.CommandEvent) (err error) {
	if err = event.DeferCreateMessage(false); err != nil {
		return
	}

	return err
}

func (c *downloadCommand) executeYtShorts(event *handler.CommandEvent) (err error) {
	if err = event.DeferCreateMessage(false); err != nil {
		return
	}

	rawUrl, _ := event.SlashCommandInteractionData().OptString("url")
	parsedUrl, err := url2.Parse(rawUrl)
	if err != nil {
		_, err = event.UpdateInteractionResponse(discord.MessageUpdate{
			Embeds: &[]discord.Embed{
				response.CreateEmbed(response.ColorError, pointy.String(fmt.Sprintf("Please input a valid link")), pointy.Bool(true)).
					Build(),
			},
		})
		return
	}

	parsedUrl.RawQuery = ""
	url := parsedUrl.String()

	vidId := c.client.GetServices().GetYouTubeClient().ResolveShortId(url)
	if vidId == nil {
		_, err = event.UpdateInteractionResponse(discord.MessageUpdate{
			Embeds: &[]discord.Embed{
				response.CreateEmbed(response.ColorError, pointy.String("The provided url is not a YouTube shorts video."), pointy.Bool(true)).
					Build(),
			},
		})
		return
	}

	vid, resolveErr := c.client.GetServices().GetYouTubeClient().ResolveVideo(*vidId)
	if resolveErr != nil {
		_, err = event.UpdateInteractionResponse(discord.MessageUpdate{
			Embeds: &[]discord.Embed{
				response.CreateEmbed(response.ColorError, pointy.String(fmt.Sprintf("Failed to obtain video's data: %v", resolveErr.Error())), pointy.Bool(true)).
					Build(),
			},
		})
		return
	}

	formats := vid.Formats.WithAudioChannels()
	stream, _, err := c.client.GetServices().GetYouTubeClient().GetResolver().GetStream(vid, &formats[0])

	buf, err := io.ReadAll(stream)
	if err != nil {
		_, err = event.UpdateInteractionResponse(discord.MessageUpdate{
			Embeds: &[]discord.Embed{
				response.CreateEmbed(response.ColorError, pointy.String(fmt.Sprintf("Failed to obtain video buffer: %v", err.Error())), pointy.Bool(true)).
					Build(),
			},
		})
		return
	}

	guild, _ := event.Guild()
	author := event.User()

	title := utils.EscapeMarkdown(vid.Title, utils.EscapeMarkdownOptions{
		Bold:              true,
		BulletedList:      true,
		CodeBlock:         true,
		CodeBlockContent:  true,
		Escape:            true,
		Heading:           true,
		InlineCode:        true,
		InlineCodeContent: true,
		Italic:            true,
		MaskedLink:        true,
		NumberedList:      true,
		Spoiler:           true,
		Strikethrough:     true,
		Underline:         true,
	})

	if c.client.GetServices().IsMediaTooLarge(guild, buf) {
		if msg, boostErr := c.client.GetServices().SendMediaToWebhook(
			discord.NewFile(fmt.Sprintf("%s.mp4", vidId), "", bytes.NewReader(buf)),
			guild,
			author); boostErr == nil {
			msg := discord.NewMessageUpdateBuilder().
				SetContentf("### **[%s](<%s>)**\n"+
					"> %s\n"+
					"%s",
					vid.Author,
					url,
					title,
					msg.Attachments[0].ProxyURL,
				)
			_, err = event.UpdateInteractionResponse(msg.Build())
			return
		} else {
			_, err = event.UpdateInteractionResponse(discord.MessageUpdate{
				Embeds: &[]discord.Embed{
					response.CreateEmbed(response.ColorError, pointy.String("The file is too big to be sent."), pointy.Bool(true)).
						Build(),
				},
			})
			return
		}
	}

	msg := discord.NewMessageUpdateBuilder().
		SetFiles(discord.NewFile(fmt.Sprintf("%s.mp4", vidId), "", bytes.NewReader(buf))).
		SetContentf("**Requested by %s**", event.User().Mention()).
		AddEmbeds(
			response.CreateEmbed(response.ColorDiscordDark, nil, nil).
				SetTitlef("**%s**", vid.Author).
				SetURL(url).
				SetDescription(title).
				Build())
	_, err = event.UpdateInteractionResponse(msg.Build())
	return
}

func (c *downloadCommand) executeTikTok(event *handler.CommandEvent) (err error) {
	if err = event.DeferCreateMessage(false); err != nil {
		return
	}

	url, _ := event.SlashCommandInteractionData().OptString("url")
	postId, resolveErr := c.client.GetServices().GetTikTokClient().ResolvePostId(url)

	if resolveErr != nil {
		_, err := event.UpdateInteractionResponse(discord.MessageUpdate{
			Embeds: &[]discord.Embed{
				response.CreateEmbed(response.ColorError, pointy.String(fmt.Sprintf("Failed to obtain post's id: %v", resolveErr.Error())), pointy.Bool(true)).
					Build(),
			},
		})
		if err != nil {
			return err
		}
	}

	postData, respErr := c.client.GetServices().GetTikTokClient().ResolvePost(postId)

	if respErr != nil {
		_, err := event.UpdateInteractionResponse(discord.MessageUpdate{
			Embeds: &[]discord.Embed{
				response.CreateEmbed(response.ColorError, pointy.String(fmt.Sprintf("Failed to obtain post data: %v", respErr.Error())), pointy.Bool(true)).
					Build(),
			},
		})
		if err != nil {
			return err
		}
	}

	parsedData := c.client.GetServices().GetTikTokClient().ParseRawPost(*postData)

	if parsedData.UrlType == "image" {
		_, err := event.UpdateInteractionResponse(discord.MessageUpdate{
			Embeds: &[]discord.Embed{
				response.CreateEmbed(response.ColorError, pointy.String("Slideshow image isn't supported as for now."), pointy.Bool(true)).
					Build(),
			},
		})
		if err != nil {
			return err
		}
	}

	candidates := []string{
		parsedData.VideoData.HDVideoURL,
		parsedData.VideoData.VideoURL,
	}

	for _, url := range candidates {
		res, mediaRespErr := c.client.GetServices().DownloadMedia(url)

		if mediaRespErr != nil {
			continue
		}

		guild, _ := event.Guild()
		author := event.User()

		caption := utils.EscapeMarkdown(parsedData.Caption, utils.EscapeMarkdownOptions{
			Bold:              true,
			BulletedList:      true,
			CodeBlock:         true,
			CodeBlockContent:  true,
			Escape:            true,
			Heading:           true,
			InlineCode:        true,
			InlineCodeContent: true,
			Italic:            true,
			MaskedLink:        true,
			NumberedList:      true,
			Spoiler:           true,
			Strikethrough:     true,
			Underline:         true,
		})

		if c.client.GetServices().IsMediaTooLarge(guild, res.Body()) {
			if msg, boostErr := c.client.GetServices().SendMediaToWebhook(
				discord.NewFile(fmt.Sprintf("%s.mp4", postId), "", bytes.NewReader(res.Body())),
				guild,
				author); boostErr == nil {
				msg := discord.NewMessageUpdateBuilder().
					SetContentf("### **[@%s](<%s>)**\n"+
						"> **❤️ `%s` • 💬 `%s` • ▶️ `%s`**\n"+
						"> %s\n"+
						"%s",
						parsedData.Author.UniqueId,
						url,
						strconv.Itoa(parsedData.Statistics.DiggCount), strconv.Itoa(parsedData.Statistics.CommentCount), strconv.Itoa(parsedData.Statistics.PlayCount),
						caption,
						msg.Attachments[0].ProxyURL,
					)
				_, err = event.UpdateInteractionResponse(msg.Build())
				return
			} else {
				_, err = event.UpdateInteractionResponse(discord.MessageUpdate{
					Embeds: &[]discord.Embed{
						response.CreateEmbed(response.ColorError, pointy.String("The file is too big to be sent."), pointy.Bool(true)).
							Build(),
					},
				})
				return
			}
		}

		msg := discord.NewMessageUpdateBuilder().
			SetFiles(discord.NewFile(fmt.Sprintf("%s.mp4", postId), "", bytes.NewReader(res.Body()))).
			SetContentf("**Requested by %s**", event.User().Mention()).
			AddEmbeds(
				response.CreateEmbed(response.ColorDiscordDark, nil, nil).
					SetTitlef("**@%s**", parsedData.Author.UniqueId).
					SetURL(url).
					SetDescription(fmt.Sprintf("%s\n\n**❤️ `%s` • 💬 `%s` • ▶️ `%s`**", caption, strconv.Itoa(parsedData.Statistics.DiggCount), strconv.Itoa(parsedData.Statistics.CommentCount), strconv.Itoa(parsedData.Statistics.PlayCount))).
					Build())
		_, err = event.UpdateInteractionResponse(msg.Build())
		return
	}

	_, err = event.UpdateInteractionResponse(discord.MessageUpdate{
		Embeds: &[]discord.Embed{
			response.CreateEmbed(response.ColorError, pointy.String("Failed to download the video."), pointy.Bool(true)).Build(),
		},
	})
	return err
}

func NewDownloadCommand(client client.Client) commands.Command {
	return &downloadCommand{client}
}

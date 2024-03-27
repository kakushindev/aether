package downloader

import (
	"bytes"
	"context"
	"fmt"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/kakushindev/aether/client"
	"github.com/kakushindev/aether/commands"
	"github.com/kakushindev/aether/response"
	"github.com/kakushindev/aether/utils"
	"github.com/redis/go-redis/v9"
	"go.openly.dev/pointy"
	"io"
	"log/slog"
	url2 "net/url"
	"strconv"
	"strings"
	"sync"
	"time"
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
	h.Component("/tiktok_downloader/{authorId}/{type}", c.handleTikTokImagePagination)
}

func (c *downloadCommand) handleTikTokImagePagination(event *handler.ComponentEvent) error {
	acknowledged := false
	var authorId = event.Variables["authorId"]
	var buttonType = event.Variables["type"]

	if event.Member().User.ID.String() != authorId {
		return event.CreateMessage(
			discord.NewMessageCreateBuilder().
				SetEmbeds(
					response.CreateEmbed(
						response.ColorError,
						pointy.String("You are not allowed to use this button."),
						pointy.Bool(true),
					).Build(),
				).
				SetFlags(discord.MessageFlagEphemeral).
				Build(),
		)
	}

	embed := event.Message.Embeds[0]
	awemeId, err := c.client.GetServices().GetTikTokClient().ResolvePostId(embed.URL)

	if err != nil {
		return event.CreateMessage(
			discord.NewMessageCreateBuilder().
				SetEmbeds(
					response.CreateEmbed(
						response.ColorError,
						pointy.String("Couldn't extract post ID"),
						pointy.Bool(true),
					).Build(),
				).
				SetFlags(discord.MessageFlagEphemeral).
				Build(),
		)
	}

	oldCurrentPage, err := strconv.Atoi(strings.Split(embed.Footer.Text, " ")[1])
	totalPage, err := strconv.Atoi(strings.Split(embed.Footer.Text, " ")[3])

	currentPage := oldCurrentPage - 1

	if err != nil {
		return event.CreateMessage(
			discord.NewMessageCreateBuilder().
				SetEmbeds(
					response.CreateEmbed(
						response.ColorError,
						pointy.String("Could not extract page information"),
						pointy.Bool(true),
					).Build(),
				).
				SetFlags(discord.MessageFlagEphemeral).
				Build(),
		)
	}

	var images = c.client.Redis().ZRange(context.Background(), fmt.Sprintf("image:%s", awemeId), 0, -1).Val()
	var referencedMessageContent string

	if event.Message.MessageReference.MessageID != nil {
		if msgData, err := event.Client().Rest().GetMessage(
			event.Channel().ID(), *event.Message.MessageReference.MessageID); err == nil {
			referencedMessageContent = msgData.Content
		}
	}

	var isSpoiler = false
	var downloadAudio = false
	var isFill = false

	if strings.Contains(referencedMessageContent, "--fill") || strings.Contains(referencedMessageContent, "--max") {
		isFill = true
	}

	if strings.Contains(referencedMessageContent, "--spoiler") {
		isSpoiler = true
	}

	if strings.Contains(referencedMessageContent, "--audio") {
		downloadAudio = true
	}

	audioUrl := c.client.Redis().Get(context.Background(), fmt.Sprintf("audio:%s", awemeId)).Val()

	// Re-download missing images
	if len(images) == 0 || (audioUrl == "" && downloadAudio) {
		acknowledged = true
		_ = event.CreateMessage(
			discord.NewMessageCreateBuilder().
				SetEmbeds(
					response.CreateEmbed(
						response.ColorInfo,
						pointy.String("Revalidating images. Please wait."),
						pointy.Bool(true),
					).Build(),
				).
				SetFlags(discord.MessageFlagEphemeral).
				Build(),
		)
		postData, err := c.client.GetServices().GetTikTokClient().ResolvePost(awemeId)
		guild, _ := event.Guild()
		slog.Info(fmt.Sprintf("revalidating %s's images in %s", awemeId, guild.Name))
		if err != nil {
			_, err = event.CreateFollowupMessage(
				discord.NewMessageCreateBuilder().
					SetEmbeds(
						response.CreateEmbed(
							response.ColorError,
							pointy.String("Failed to re-download post data"),
							pointy.Bool(true),
						).Build(),
					).
					SetFlags(discord.MessageFlagEphemeral).
					Build(),
			)
			return err
		}

		parsedData := c.client.GetServices().GetTikTokClient().ParseRawPost(*postData)
		audioUrl = parsedData.Music.PlayUrl.Uri
		images = append(images, parsedData.ImageData.Images...)
		// Add images and audio to Redis asynchronously
		go func() {
			if c.client.Redis().Exists(context.Background(), fmt.Sprintf("image:%s", awemeId)).Val() == 0 {
				for i, image := range images {
					c.client.Redis().ZAdd(context.Background(), fmt.Sprintf("image:%s", awemeId), redis.Z{
						Score:  float64(i),
						Member: image,
					})
				}
				c.client.Redis().Expire(context.Background(), fmt.Sprintf("image:%s", awemeId), time.Hour*24*14)
			}
			c.client.Redis().Set(context.Background(), fmt.Sprintf("audio:%s", awemeId), audioUrl, time.Hour*24*14)
		}()
	}

	chunkedImages := utils.ChunkSlice(images, 9)

	if !isFill {
		chunkedImages = utils.ChunkSlice(images, 1)
	}

	switch buttonType {
	case "prev":
		{
			currentPage -= 1
			currentPage = ((currentPage % totalPage) + totalPage) % totalPage

			if downloadAudio {
				chunkedImages[currentPage] = append(chunkedImages[currentPage], audioUrl)
			}

			embed.Footer = &discord.EmbedFooter{
				Text: fmt.Sprintf("Page %d of %d", currentPage+1, totalPage),
			}

			var files []*discord.File

			if isFill {
				files = c.downloadTikTokMedia(chunkedImages[currentPage], isSpoiler, downloadAudio)
			} else {
				embed.Image = &discord.EmbedResource{URL: chunkedImages[currentPage][0]}
				if downloadAudio {
					files = c.downloadTikTokMedia([]string{audioUrl}, isSpoiler, true)
				}
			}

			updatedMsg := discord.NewMessageUpdateBuilder().
				SetEmbeds(embed).
				SetContent(event.Message.Content)

			updatedMsg.SetFiles(files...)

			if acknowledged {
				_, err = event.Client().Rest().UpdateMessage(
					event.Channel().ID(), event.Message.ID, updatedMsg.Build(),
				)
				return err
			} else {
				return event.UpdateMessage(updatedMsg.Build())
			}
		}
	case "next":
		{
			currentPage += 1
			currentPage = ((currentPage % totalPage) + totalPage) % totalPage

			if downloadAudio {
				chunkedImages[currentPage] = append(chunkedImages[currentPage], audioUrl)
			}

			embed.Footer = &discord.EmbedFooter{
				Text: fmt.Sprintf("Page %d of %d", currentPage+1, totalPage),
			}

			var files []*discord.File

			if isFill {
				files = c.downloadTikTokMedia(chunkedImages[currentPage], isSpoiler, downloadAudio)
			} else {
				embed.Image = &discord.EmbedResource{URL: chunkedImages[currentPage][0]}
				if downloadAudio {
					files = c.downloadTikTokMedia([]string{audioUrl}, isSpoiler, true)
				}
			}

			updatedMsg := discord.NewMessageUpdateBuilder().
				SetEmbeds(embed).
				SetContent(event.Message.Content)

			updatedMsg.SetFiles(files...)

			if acknowledged {
				_, err = event.Client().Rest().UpdateMessage(
					event.Channel().ID(), event.Message.ID, updatedMsg.Build(),
				)
				return err
			} else {
				return event.UpdateMessage(updatedMsg.Build())
			}
		}
	case "delete":
		{
			return event.Client().Rest().DeleteMessage(event.Channel().ID(), event.Message.ID)
		}
	}
	return nil
}

func (c *downloadCommand) downloadTikTokMedia(images []string, isSpoiler bool, hasAudio bool) []*discord.File {
	var files []*discord.File
	var wg sync.WaitGroup
	for i, image := range images {
		image := image
		wg.Add(1)
		i := i
		go func() {
			defer wg.Done()
			res, err := c.client.GetServices().DownloadMedia(image)
			if err != nil {
				return
			}
			contentType := res.Header().Get("Content-Type")

			// Audio must be the last file
			if i == len(images)-1 && hasAudio {
				contentType = "audio/mp3"
				files = append(files, discord.NewFile(fmt.Sprintf("audio.%s", strings.Split(contentType, "/")[1]), "", bytes.NewReader(res.Body())))
				return
			}

			if isSpoiler {
				files = append(files, discord.NewFile(fmt.Sprintf("SPOILER_%s.%s", strconv.Itoa(i), strings.Split(contentType, "/")[1]), "", bytes.NewReader(res.Body())))
				return
			}

			files = append(files, discord.NewFile(fmt.Sprintf("%s.%s", strconv.Itoa(i), strings.Split(contentType, "/")[1]), "", bytes.NewReader(res.Body())))
		}()
	}
	wg.Wait()

	return files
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
				response.CreateEmbed(response.ColorError, pointy.String("Slideshow image isn't supported as for now (send the link directly instead)."), pointy.Bool(true)).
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

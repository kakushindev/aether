package downloader

import (
	"bytes"
	"fmt"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/snowflake/v2"
	"github.com/kakushindev/aether/client"
	"github.com/kakushindev/aether/commands"
	"github.com/kakushindev/aether/response"
	"github.com/kakushindev/aether/services/instagram"
	"github.com/kakushindev/aether/utils"
	"go.openly.dev/pointy"
	"io"
	url2 "net/url"
	"strconv"
	"strings"
	"sync"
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
	h.Component("/ig_dwnldr/{authorId}/{type}/{postId}/{currentPage}", c.handleInstagramPagination)
}

func (c *downloadCommand) handleInstagramPagination(event *handler.ComponentEvent) error {
	if err := event.DeferUpdateMessage(); err != nil {
		return err
	}

	var authorId = event.Vars["authorId"]
	var buttonType = event.Vars["type"]
	var rawCurrentPage = event.Vars["currentPage"]
	var postId = event.Vars["postId"]
	var guild, _ = event.Guild()

	if event.Member().User.ID.String() != authorId {
		if _, err := event.CreateFollowupMessage(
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
		); err != nil {
			return err
		}
	}

	currentPage, err := strconv.Atoi(rawCurrentPage)
	if err != nil {
		if _, err := event.CreateFollowupMessage(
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
		); err != nil {
			return err
		}
	}

	rawPostData, err := c.client.GetServices().GetSnaptikClient().FetchInstagram(fmt.Sprintf("https://www.instagram.com/p/%s", postId))
	if err != nil {
		if _, err := event.CreateFollowupMessage(
			discord.NewMessageCreateBuilder().
				SetEmbeds(
					response.CreateEmbed(
						response.ColorError,
						pointy.String("Failed to obtain post data"),
						pointy.Bool(true),
					).Build(),
				).
				SetFlags(discord.MessageFlagEphemeral).
				Build(),
		); err != nil {
			return err
		}
	}

	var postData = c.client.GetServices().GetSnaptikClient().ParseRawInstagramPost(*rawPostData)
	var media = postData.Media
	var referencedMessageContent string
	var referencedMessageId snowflake.ID

	if event.Message.MessageReference.MessageID != nil {
		if msgData, err := event.Client().Rest().GetMessage(
			event.Channel().ID(), *event.Message.MessageReference.MessageID); err == nil {
			referencedMessageContent = msgData.Content
			referencedMessageId = msgData.ID
		}
	}

	var isSpoiler = strings.Contains(referencedMessageContent, "--spoiler")
	var isFill = strings.Contains(referencedMessageContent, "--fill") || strings.Contains(referencedMessageContent, "--max")
	var embed = response.CreateEmbed(response.ColorError, pointy.String(""), pointy.Bool(true))

	chunkedMedia := utils.ChunkSlice(media, 9)
	if !isFill {
		chunkedMedia = utils.ChunkSlice(media, 1)
	}

	totalPage := len(chunkedMedia)
	var baseMessageBuilderPayload = &instagram.ToReadableMessageOpts{
		Author:             event.Member().User,
		AttachmentUrl:      nil,
		Files:              nil,
		MessageReference:   referencedMessageId,
		Data:               postData,
		CurrentPage:        nil,
		TotalPages:         nil,
		AppendFilesOnEmbed: nil,
	}

	switch buttonType {
	case "prev":
		{
			currentPage -= 1
			currentPage = ((currentPage % totalPage) + totalPage) % totalPage

			baseMessageBuilderPayload.CurrentPage = pointy.Int(currentPage)
			baseMessageBuilderPayload.TotalPages = pointy.Int(totalPage)
			updatedPageData := chunkedMedia[currentPage]

			var updatedMsgPayload *discord.MessageCreateBuilder

			if isFill {
				var files = c.downloadInstagramMedia(updatedPageData, isSpoiler)
				baseMessageBuilderPayload.Files = &files
			} else {
				// If the pagination is not maximized, we can't append the embed
				firstMedia := updatedPageData[0]
				if firstMedia.IsVideo {
					res, mediaRespErr := c.client.GetServices().DownloadMedia(firstMedia.Url)
					if mediaRespErr != nil {
						embed.SetDescriptionf(
							"Failed to download the [media](%s)", firstMedia.Url,
						)
					}

					if mediaRespErr == nil {
						if c.client.GetServices().IsMediaTooLarge(guild, res.Body()) {
							if msg, boostErr := c.client.GetServices().SendMediaToWebhook(
								discord.NewFile(fmt.Sprintf("%s.mp4", postData.Id), "", bytes.NewReader(res.Body())),
								guild,
								event.User()); boostErr == nil {
								baseMessageBuilderPayload.AttachmentUrl = &msg.Attachments[0].ProxyURL
							} else {
								embed.SetDescriptionf(
									"The [media](%s) is too big to be sent. Consider boosting this server", firstMedia.Url,
								)
							}
						} else {
							var files = c.downloadInstagramMedia(updatedPageData, isSpoiler)
							baseMessageBuilderPayload.Files = &files
						}
					}
				} else {
					baseMessageBuilderPayload.AttachmentUrl = &updatedPageData[0].Url
					baseMessageBuilderPayload.AppendFilesOnEmbed = pointy.Bool(true)
				}
			}

			updatedMsgPayload = c.client.GetServices().InstagramClient().ToReadableMessage(*baseMessageBuilderPayload)
			updatedMsg := discord.NewMessageUpdateBuilder().
				SetContent(updatedMsgPayload.Content).AddContainerComponents(
				c.client.GetServices().InstagramClient().CreatePaginationComponents(
					authorId, currentPage, postId))

			if len(updatedMsgPayload.Files) > 0 {
				updatedMsg.SetFiles(updatedMsgPayload.Files...)
			} else {
				updatedMsg.ClearFiles()
			}

			if len(updatedMsgPayload.Embeds) > 0 {
				updatedMsg.SetEmbeds(updatedMsgPayload.Embeds...)
			} else {
				updatedMsg.ClearEmbeds()
			}

			var p = updatedMsg.Build()
			if len(updatedMsgPayload.Files) == 0 {
				// FIXME: This is a workaround to remove attachment
				p.Attachments = &[]discord.AttachmentUpdate{}
			}
			if _, err := event.Client().Rest().UpdateMessage(event.Channel().ID(), event.Message.ID, p); err != nil {
				return err
			}
			break
		}
	case "next":
		{
			currentPage += 1
			currentPage = ((currentPage % totalPage) + totalPage) % totalPage

			baseMessageBuilderPayload.CurrentPage = pointy.Int(currentPage)
			baseMessageBuilderPayload.TotalPages = pointy.Int(totalPage)
			updatedPageData := chunkedMedia[currentPage]

			var updatedMsgPayload *discord.MessageCreateBuilder

			if isFill {
				var files = c.downloadInstagramMedia(updatedPageData, isSpoiler)
				baseMessageBuilderPayload.Files = &files
			} else {
				// If the pagination is not maximized, we can't append the embed
				firstMedia := updatedPageData[0]
				if firstMedia.IsVideo {
					res, mediaRespErr := c.client.GetServices().DownloadMedia(firstMedia.Url)
					if mediaRespErr != nil {
						embed.SetDescriptionf(
							"Failed to download the [media](%s)", firstMedia.Url,
						)
					}

					if mediaRespErr == nil {
						if c.client.GetServices().IsMediaTooLarge(guild, res.Body()) {
							if msg, boostErr := c.client.GetServices().SendMediaToWebhook(
								discord.NewFile(fmt.Sprintf("%s.mp4", postData.Id), "", bytes.NewReader(res.Body())),
								guild,
								event.User()); boostErr == nil {
								baseMessageBuilderPayload.AttachmentUrl = &msg.Attachments[0].ProxyURL
							} else {
								embed.SetDescriptionf(
									"The [media](%s) is too big to be sent. Consider boosting this server", firstMedia.Url,
								)
							}
						} else {
							var files = c.downloadInstagramMedia(updatedPageData, isSpoiler)
							baseMessageBuilderPayload.Files = &files
						}
					}
				} else {
					baseMessageBuilderPayload.AttachmentUrl = &updatedPageData[0].Url
					baseMessageBuilderPayload.AppendFilesOnEmbed = pointy.Bool(true)
				}
			}

			updatedMsgPayload = c.client.GetServices().InstagramClient().ToReadableMessage(*baseMessageBuilderPayload)
			updatedMsg := discord.NewMessageUpdateBuilder().
				SetContent(updatedMsgPayload.Content).AddContainerComponents(
				c.client.GetServices().InstagramClient().CreatePaginationComponents(
					authorId, currentPage, postId))

			if len(updatedMsgPayload.Files) > 0 {
				updatedMsg.SetFiles(updatedMsgPayload.Files...)
			} else {
				updatedMsg.ClearFiles()
			}

			if len(updatedMsgPayload.Embeds) > 0 {
				updatedMsg.SetEmbeds(updatedMsgPayload.Embeds...)
			} else {
				updatedMsg.ClearEmbeds()
			}

			var p = updatedMsg.Build()
			if len(updatedMsgPayload.Files) == 0 {
				p.Attachments = &[]discord.AttachmentUpdate{}
			}
			if _, err := event.Client().Rest().UpdateMessage(event.Channel().ID(), event.Message.ID, p); err != nil {
				return err
			}
			break
		}
	case "delete":
		{
			return event.Client().Rest().DeleteMessage(event.Channel().ID(), event.Message.ID)
		}
	}
	return nil
}

func (c *downloadCommand) handleTikTokImagePagination(event *handler.ComponentEvent) error {
	var authorId = event.Vars["authorId"]
	var buttonType = event.Vars["type"]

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

	awemeData, err := c.client.GetServices().GetTikTokClient().FetchPost(awemeId)
	if err != nil {
		return event.CreateMessage(
			discord.NewMessageCreateBuilder().
				SetEmbeds(
					response.CreateEmbed(
						response.ColorError,
						pointy.String("Failed to obtain post data"),
						pointy.Bool(true),
					).Build(),
				).
				SetFlags(discord.MessageFlagEphemeral).
				Build(),
		)
	}

	var images = awemeData.ImageData.Images
	var referencedMessageContent string

	if event.Message.MessageReference.MessageID != nil {
		if msgData, err := event.Client().Rest().GetMessage(
			event.Channel().ID(), *event.Message.MessageReference.MessageID); err == nil {
			referencedMessageContent = msgData.Content
		}
	}

	var isSpoiler = strings.Contains(referencedMessageContent, "--spoiler")
	var downloadAudio = strings.Contains(referencedMessageContent, "--audio")
	var isFill = strings.Contains(referencedMessageContent, "--fill") || strings.Contains(referencedMessageContent, "--max")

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
				chunkedImages[currentPage] = append(chunkedImages[currentPage], awemeData.Music.PlayUrl.Uri)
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
					files = c.downloadTikTokMedia([]string{awemeData.Music.PlayUrl.Uri}, isSpoiler, true)
				}
			}

			updatedMsg := discord.NewMessageUpdateBuilder().
				SetEmbeds(embed).
				SetContent(event.Message.Content)

			updatedMsg.SetFiles(files...)

			return event.UpdateMessage(updatedMsg.Build())
		}
	case "next":
		{
			currentPage += 1
			currentPage = ((currentPage % totalPage) + totalPage) % totalPage

			if downloadAudio {
				chunkedImages[currentPage] = append(chunkedImages[currentPage], awemeData.Music.PlayUrl.Uri)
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
					files = c.downloadTikTokMedia([]string{awemeData.Music.PlayUrl.Uri}, isSpoiler, true)
				}
			}

			updatedMsg := discord.NewMessageUpdateBuilder().
				SetEmbeds(embed).
				SetContent(event.Message.Content)

			updatedMsg.SetFiles(files...)

			return event.UpdateMessage(updatedMsg.Build())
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

func (c *downloadCommand) downloadInstagramMedia(medias []instagram.Media, isSpoiler bool) []*discord.File {
	var files []*discord.File
	var wg sync.WaitGroup
	for i, media := range medias {
		media := media
		wg.Add(1)
		i := i
		go func() {
			defer wg.Done()
			res, err := c.client.GetServices().DownloadMedia(media.Url)
			if err != nil {
				return
			}
			contentType := res.Header().Get("Content-Type")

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

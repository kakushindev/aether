package listeners

import (
	"bytes"
	"context"
	"fmt"
	"github.com/gabriel-vasile/mimetype"
	"github.com/icza/gox/gox"
	"github.com/kakushindev/aether/services/instagram"
	"github.com/kakushindev/aether/services/snaptik"
	"log/slog"
	url2 "net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/snowflake/v2"
	"github.com/kakushindev/aether/client"
	"github.com/kakushindev/aether/response"
	"github.com/kakushindev/aether/utils"
	"go.openly.dev/pointy"
	"mvdan.cc/xurls/v2"
)

type MessageCreate interface {
	OnEvent(event *events.MessageCreate)
}
type messageCreate struct {
	client.Client
	userQueue map[string]bool
}

func NewMessageCreate(client client.Client) MessageCreate {
	return &messageCreate{Client: client, userQueue: map[string]bool{}}
}

func (m messageCreate) OnEvent(event *events.MessageCreate) {
	if event.Message.Author.Bot {
		return
	}

	if event.Message.Content == "" {
		return
	}

	ch, _ := event.Channel()
	author := event.Message.Author
	authorId := author.ID
	guild, _ := event.Guild()
	botMember, ok := event.Client().Caches().Member(*event.GuildID, event.Client().ID())
	if !ok {
		slog.Warn("failed to get bot member from cache")
		return
	}

	botPerms := event.Client().Caches().MemberPermissionsInChannel(ch, botMember)
	if botPerms.
		Missing(discord.PermissionSendMessages, discord.PermissionAttachFiles, discord.PermissionEmbedLinks) {
		return
	}

	rxStrict := xurls.Strict()
	allUrls := rxStrict.FindAllString(event.Message.Content, -1)
	var tiktokUrls []string
	var instagramUrls []string

	if len(allUrls) > 0 && regexp.MustCompile(`^http(s)?:\/\/(twitter)|(x)\.com\/(?:#!\/)?(\w+)\/status(es)?\/(\d+)`).MatchString(allUrls[0]) {
		m.processTwitter(event, allUrls[0])
		return
	}

urlCheckLoop:
	for _, url := range allUrls {
		if m.Client.GetServices().InstagramClient().IsInstagramPost(url) {
			if len(instagramUrls) > m.Client.GetConfig().MaxInstagramUrlPerMessage {
				continue
			}

			// Check dupe
			for _, igUrl := range instagramUrls {
				if igUrl == url {
					continue urlCheckLoop
				}
			}

			parsedUrl, _ := url2.Parse(url)
			// Remove all queries from the url (shit trackers)
			parsedUrl.RawQuery = ""
			instagramUrls = append(instagramUrls, parsedUrl.String())
			continue
		}

		if m.Client.GetServices().GetTikTokClient().IsTikTokPost(url) {
			if len(tiktokUrls) > m.Client.GetConfig().MaxTiktokUrlPerMessage {
				continue
			}
			// Check dupe
			for _, tiktokUrl := range tiktokUrls {
				if tiktokUrl == url {
					continue urlCheckLoop
				}
			}

			parsedUrl, _ := url2.Parse(url)
			// Remove all queries from the url (shit trackers)
			parsedUrl.RawQuery = ""
			tiktokUrls = append(tiktokUrls, parsedUrl.String())
			continue
		}
	}

	if len(tiktokUrls) > 0 || len(instagramUrls) > 0 {
		if m.userQueue[authorId.String()] {
			_, _ = event.Client().Rest().CreateMessage(event.ChannelID,
				discord.NewMessageCreateBuilder().
					AddEmbeds(
						response.CreateEmbed(
							response.ColorWarning,
							pointy.String("You still have a pending request. Please wait until the previous one is finished."),
							pointy.Bool(true),
						).Build(),
					).
					SetMessageReferenceByID(event.MessageID).
					SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{authorId}}).
					Build(),
			)
			return
		}

		if botPerms.Has(discord.PermissionManageMessages) {
			go func() {
				// Wait for embed
				time.Sleep(time.Second * 4)
				_, err := event.Client().Rest().UpdateMessage(event.ChannelID, event.MessageID, discord.NewMessageUpdateBuilder().
					SetFlags(discord.MessageFlagSuppressEmbeds).Build())
				if err != nil {
					slog.Warn("failed to suppress %s's embed on %s", event.MessageID.String(), guild.Name)
				}
			}()
		}

		_ = event.Client().Rest().SendTyping(event.ChannelID)
	}

	// Process links simultaneously
	if len(instagramUrls) > 0 {
		go func() {
			processInstagram(&m, event, instagramUrls)
		}()
	}

	if len(tiktokUrls) > 0 {
		go func() {
			processTiktok(&m, event, tiktokUrls)
		}()
	}
}

func processInstagram(m *messageCreate, event *events.MessageCreate, urls []string) {
	author := event.Message.Author
	authorId := author.ID
	guild, _ := event.Guild()

	var wg sync.WaitGroup
	for _, igUrl := range urls {
		m.userQueue[authorId.String()] = true
		url := igUrl
		wg.Add(1)
		go func() {
			slog.Info(fmt.Sprintf("processing %s for @%s in %s", url, author.Username, guild.Name))
			defer wg.Done()
			//postId, resolveErr := m.Client.GetServices().InstagramClient().ResolvePostId(url)
			//
			//if resolveErr != nil {
			//	_, _ = event.Client().Rest().CreateMessage(event.ChannelID,
			//		discord.NewMessageCreateBuilder().
			//			AddEmbeds(
			//				response.CreateEmbed(
			//					response.ColorError,
			//					pointy.String(fmt.Sprintf("(%s) Couldn't resolve the post's id:\n```go\n%v```", url, resolveErr.Error())),
			//					pointy.Bool(true),
			//				).Build(),
			//			).
			//			SetMessageReferenceByID(event.MessageID).
			//			SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{authorId}}).
			//			Build(),
			//	)
			//	return
			//}

			rawPostData, respErr := m.Client.GetServices().GetSnaptikClient().FetchInstagram(url)

			if respErr != nil {
				postUrl, _ := url2.Parse(url)
				postUrl.Host = "ddinstagram.com"

				_, _ = event.Client().Rest().CreateMessage(event.ChannelID,
					discord.NewMessageCreateBuilder().
						SetContent(postUrl.String()).
						SetMessageReferenceByID(event.MessageID).
						SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{authorId}}).
						Build(),
				)
				return
			}

			postData := m.Client.GetServices().GetSnaptikClient().ParseRawInstagramPost(*rawPostData)

			if len(postData.Media) < 1 {
				return
			}

			// Handle single media
			if len(postData.Media) == 1 {
				m.processSingleInstagramPost(event, postData)
				return
			}

			// Handle multiple media
			m.processMultipleInstagramMedia(event, postData)
			return
		}()
	}

	wg.Wait()
	delete(m.userQueue, authorId.String())
}

func (m messageCreate) processMultipleInstagramMedia(event *events.MessageCreate, postData *instagram.ParsedData) {
	author := event.Message.Author
	guild, _ := event.Guild()

	var isSpoiler = strings.Contains(event.Message.Content, "--spoiler")
	var isFill = strings.Contains(event.Message.Content, "--fill") || strings.Contains(event.Message.Content, "--max")

	var files []*discord.File
	var wg sync.WaitGroup

	var chunkedMedia = utils.ChunkSlice(postData.Media, 9)
	var firstPage = chunkedMedia[0]

	if isFill {
		hasVideo := false
		for i, media := range firstPage {
			wg.Add(1)
			media := media
			i := i
			if media.IsVideo && !hasVideo {
				hasVideo = true
			}

			go func() {
				defer wg.Done()
				var res, mediaRespErr = m.Client.GetServices().DownloadMedia(media.Url)
				if mediaRespErr != nil {
					return
				}

				var contentType = res.Header().Get("Content-Type")
				if isSpoiler && (strings.Contains(contentType, "image") || strings.Contains(contentType, "video")) {
					files = append(files, discord.NewFile(fmt.Sprintf("SPOILER_%s.%s", strconv.Itoa(i), strings.Split(contentType, "/")[1]), "", bytes.NewReader(res.Body())))
				} else {
					files = append(files, discord.NewFile(fmt.Sprintf("%s.%s", strconv.Itoa(i), strings.Split(contentType, "/")[1]), "", bytes.NewReader(res.Body())))
				}
			}()
		}
		wg.Wait()
	} else {
		chunkedMedia = utils.ChunkSlice(postData.Media, 1)
		firstPage = chunkedMedia[0]
	}

	embed := response.CreateEmbed(response.ColorDiscordDark, nil, nil)
	msgBuilder := discord.NewMessageCreateBuilder().
		SetMessageReferenceByID(event.MessageID).
		SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{author.ID}})
	baseMessageBuilderOpts := &instagram.ToReadableMessageOpts{
		Author:           author,
		AttachmentUrl:    nil,
		Files:            nil,
		MessageReference: event.MessageID,
		Data:             postData,
		CurrentPage:      pointy.Int(0),
		TotalPages:       pointy.Int(len(chunkedMedia)),
	}

	if isFill {
		msgBuilder = m.Client.GetServices().InstagramClient().ToReadableMessage(instagram.ToReadableMessageOpts{
			Author:           author,
			AttachmentUrl:    nil,
			Files:            &files,
			MessageReference: event.MessageID,
			Data:             postData,
		})
	} else {
		var firstMedia = firstPage[0]
		if firstMedia.IsVideo {
			res, mediaRespErr := m.Client.GetServices().DownloadMedia(firstMedia.Url)
			if mediaRespErr != nil {
				embed.SetDescriptionf(
					"Failed to download the [media](%s)", firstMedia.Url,
				)
			}

			if mediaRespErr == nil {
				if m.Client.GetServices().IsMediaTooLarge(guild, res.Body()) {
					if msg, boostErr := m.Client.GetServices().SendMediaToWebhook(
						discord.NewFile(fmt.Sprintf("%s.mp4", postData.Id), "", bytes.NewReader(res.Body())),
						guild,
						author); boostErr == nil {
						baseMessageBuilderOpts.AttachmentUrl = &msg.Attachments[0].URL
						msgBuilder = m.Client.GetServices().InstagramClient().ToReadableMessage(*baseMessageBuilderOpts)
					} else {
						embed.SetDescriptionf(
							"The [media](%s) is too big to be sent. Consider boosting this server", firstMedia.Url,
						)
						msgBuilder.SetEmbeds(embed.Build())
					}
				} else {
					// If the media doesn't exceed the limit, send it as a file
					msgBuilder.SetFiles(discord.NewFile(fmt.Sprintf("%s.mp4", postData.Id), "", bytes.NewReader(res.Body())))
				}
			}
		} else {
			baseMessageBuilderOpts.AttachmentUrl = &firstMedia.Url
			baseMessageBuilderOpts.AppendFilesOnEmbed = pointy.Bool(true)
			msgBuilder = m.Client.GetServices().InstagramClient().ToReadableMessage(*baseMessageBuilderOpts)
		}
	}

	if len(chunkedMedia) > 1 {
		// Append pagination button
		msgBuilder.SetContainerComponents(
			m.Client.GetServices().InstagramClient().CreatePaginationComponents(
				author.ID.String(), 0, postData.Id),
		)
	}

	// Send message
	_, msgErr := event.Client().Rest().CreateMessage(event.ChannelID, msgBuilder.Build())

	if msgErr != nil {
		slog.Error("failed to send instagram media", slog.Any("err", msgErr))
		return
	}
}

func (m messageCreate) processSingleInstagramPost(event *events.MessageCreate, postData *instagram.ParsedData) {
	author := event.Message.Author
	authorId := author.ID
	guild, _ := event.Guild()
	media := postData.Media[0]
	res, mediaRespErr := m.Client.GetServices().DownloadMedia(media.Url)
	if mediaRespErr != nil {
		_, _ = event.Client().Rest().CreateMessage(event.ChannelID,
			discord.NewMessageCreateBuilder().
				AddEmbeds(
					response.CreateEmbed(
						response.ColorError,
						pointy.String(fmt.Sprintf("(%s) Failed to download the video", postData.Url)),
						pointy.Bool(true),
					).Build(),
				).
				SetMessageReferenceByID(event.MessageID).
				SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{authorId}}).
				Build(),
		)
		return
	}

	if m.Client.GetServices().IsMediaTooLarge(guild, res.Body()) {
		if msg, boostErr := m.Client.GetServices().SendMediaToWebhook(
			discord.NewFile(fmt.Sprintf("%s.mp4", postData.Id), "", bytes.NewReader(res.Body())),
			guild,
			author); boostErr == nil {
			_, _ = event.Client().Rest().CreateMessage(event.ChannelID, m.Client.GetServices().InstagramClient().ToReadableMessage(
				instagram.ToReadableMessageOpts{
					Author:           author,
					AttachmentUrl:    &msg.Attachments[0].URL,
					Data:             postData,
					MessageReference: event.MessageID,
				}).Build(),
			)
			return
		} else {
			_, _ = event.Client().Rest().CreateMessage(event.ChannelID,
				discord.NewMessageCreateBuilder().
					AddEmbeds(
						response.CreateEmbed(
							response.ColorError,
							pointy.String(fmt.Sprintf("(%s) The file is too big to be sent. Consider boosting this server", media.Url)),
							pointy.Bool(true),
						).Build(),
					).
					SetMessageReferenceByID(event.MessageID).
					SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{authorId}}).
					Build(),
			)
			return
		}
	}

	_, _ = event.Client().Rest().CreateMessage(event.ChannelID,
		m.Client.GetServices().InstagramClient().ToReadableMessage(
			instagram.ToReadableMessageOpts{
				Author:           author,
				Files:            &[]*discord.File{discord.NewFile(fmt.Sprintf("%s.mp4", postData.Id), "", bytes.NewReader(res.Body()))},
				Data:             postData,
				MessageReference: event.MessageID,
			}).Build())
}

func (m messageCreate) processTwitter(event *events.MessageCreate, url string) {
	ch, _ := event.Channel()
	botMember, ok := event.Client().Caches().Member(*event.GuildID, event.Client().ID())
	if !ok {
		slog.Warn("failed to get bot member from cache")
		return
	}
	botPerms := event.Client().Caches().MemberPermissionsInChannel(ch, botMember)

	author := event.Message.Author
	authorId := author.ID
	guild, _ := event.Guild()

	if botPerms.Has(discord.PermissionManageMessages) {
		go func() {
			time.Sleep(time.Second * 2)
			_, err := event.Client().Rest().UpdateMessage(event.ChannelID, event.MessageID, discord.NewMessageUpdateBuilder().
				SetFlags(discord.MessageFlagSuppressEmbeds).Build())
			if err != nil {
				slog.Warn("failed to suppress %s's embed on %s", event.MessageID.String(), guild.Name)
			}
		}()
	}

	newUrl := strings.Replace(url, "twitter.com", "fxtwitter.com", -1)

	if strings.Contains(url, "x.com") {
		newUrl = strings.Replace(url, "x.com", "fxtwitter.com", -1)
	}

	if _, err := event.Client().Rest().CreateMessage(event.ChannelID,
		discord.NewMessageCreateBuilder().
			SetContentf(newUrl).
			SetMessageReferenceByID(event.MessageID).
			SetAllowedMentions(&discord.AllowedMentions{RepliedUser: false, Users: []snowflake.ID{authorId}}).
			Build(),
	); err != nil {
		slog.Error("failed to send twitter link", slog.Any("err", err))
		return
	}
}

func processTiktok(m *messageCreate, event *events.MessageCreate, tiktokUrls []string) {
	author := event.Message.Author
	authorId := author.ID
	guild, _ := event.Guild()

	var wg sync.WaitGroup
	for _, tiktokUrl := range tiktokUrls {
		m.userQueue[authorId.String()] = true
		url := tiktokUrl
		wg.Add(1)
		go func() {
			slog.Info(fmt.Sprintf("processing %s for @%s in %s", url, author.Username, guild.Name))
			defer wg.Done()
			//postId, resolveErr := m.Client.GetServices().GetTikTokClient().ResolvePostId(url)
			//
			//if resolveErr != nil {
			//	_, _ = event.Client().Rest().CreateMessage(event.ChannelID,
			//		discord.NewMessageCreateBuilder().
			//			AddEmbeds(
			//				response.CreateEmbed(
			//					response.ColorError,
			//					pointy.String(fmt.Sprintf("(%s) Couldn't resolve the post's id:\n```go\n%v```", url, resolveErr.Error())),
			//					pointy.Bool(true),
			//				).Build(),
			//			).
			//			SetMessageReferenceByID(event.MessageID).
			//			SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{authorId}}).
			//			Build(),
			//	)
			//	return
			//}

			postData, respErr := m.Client.GetServices().GetSnaptikClient().FetchTiktok(url)

			if respErr != nil {
				_, _ = event.Client().Rest().CreateMessage(event.ChannelID,
					discord.NewMessageCreateBuilder().
						AddEmbeds(
							response.CreateEmbed(
								response.ColorError,
								pointy.String(fmt.Sprintf("(%s) Couldn't resolve post data:\n```go\n%v```", url, respErr.Error())),
								pointy.Bool(true),
							).Build(),
						).
						SetMessageReferenceByID(event.MessageID).
						SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{authorId}}).
						Build(),
				)
				return
			}

			if postData.Render != nil {
				//m.processTikTokImages(event, postData)
				postData.DL = postData.Render.Link
				m.processTikTokVideos(event, postData)
				return
			}

			m.processTikTokVideos(event, postData)
			return
		}()
	}

	wg.Wait()
	delete(m.userQueue, authorId.String())
}

func (m messageCreate) processTikTokVideos(event *events.MessageCreate, data *snaptik.TiktokResult) {
	author := event.Message.Author
	authorId := author.ID
	guild, _ := event.Guild()

	candidates := []string{
		data.DL,
		data.OriginalVideoLink,
	}

	for _, url := range candidates {
		res, mediaRespErr := m.Client.GetServices().DownloadMedia(url)

		if mediaRespErr != nil {
			continue
		}

		var filename string
		contentDispotition := res.Header().Get("Content-Disposition")
		if contentDispotition != "" && strings.Contains(contentDispotition, "filename") {
			filename = strings.ReplaceAll(strings.Split(contentDispotition, "filename=")[1], `"`, "")
		} else {
			filename = fmt.Sprintf("%s.mp4", data.AwemeID)
		}
		if m.Client.GetServices().IsMediaTooLarge(guild, res.Body()) {
			if msg, boostErr := m.Client.GetServices().SendMediaToWebhook(
				discord.NewFile(filename, "", bytes.NewReader(res.Body())),
				guild,
				author); boostErr == nil {
				_, _ = event.Client().Rest().CreateMessage(event.ChannelID, m.Client.GetServices().GetSnaptikClient().ToReadableMessage(
					snaptik.ToReadableMessageOpts{
						Author:           author,
						AttachmentUrl:    &msg.Attachments[0].URL,
						Data:             data,
						MessageReference: event.MessageID,
					}).Build(),
				)
				return
			} else {
				_, _ = event.Client().Rest().CreateMessage(event.ChannelID,
					discord.NewMessageCreateBuilder().
						AddEmbeds(
							response.CreateEmbed(
								response.ColorError,
								pointy.String(fmt.Sprintf("(%s) The file is too big to be sent. Consider boosting this server", url)),
								pointy.Bool(true),
							).Build(),
						).
						SetMessageReferenceByID(event.MessageID).
						SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{authorId}}).
						Build(),
				)
				return
			}
		}
		_, err := event.Client().Rest().CreateMessage(event.ChannelID,
			m.Client.GetServices().GetSnaptikClient().ToReadableMessage(
				snaptik.ToReadableMessageOpts{
					Author:           author,
					File:             discord.NewFile(filename, "", bytes.NewReader(res.Body())),
					Data:             data,
					MessageReference: event.MessageID,
				}).Build())
		if err != nil {
			slog.Error("failed to send video", slog.Any("err", err))
		}
		return
	}

	_, _ = event.Client().Rest().CreateMessage(event.ChannelID,
		discord.NewMessageCreateBuilder().
			AddEmbeds(
				response.CreateEmbed(
					response.ColorError,
					pointy.String(fmt.Sprintf("(%s) Failed to download the video", data.URL)),
					pointy.Bool(true),
				).Build(),
			).
			SetMessageReferenceByID(event.MessageID).
			SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{authorId}}).
			Build(),
	)
}

func (m messageCreate) processTikTokImages(event *events.MessageCreate, data *snaptik.TiktokResult) {
	var isSpoiler = strings.Contains(event.Message.Content, "--spoiler")
	var downloadAudio = strings.Contains(event.Message.Content, "--audio")
	var isFill = strings.Contains(event.Message.Content, "--fill") || strings.Contains(event.Message.Content, "--max")

	var files []*discord.File
	var author = event.Message.Author
	var caption = utils.EscapeMarkdown(data.Des, utils.EscapeMarkdownOptions{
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

	var wg sync.WaitGroup
	var chunkedImages = utils.ChunkSlice(data.Render.Img, 9)
	var firstPage = chunkedImages[0]

	if !isFill {
		chunkedImages = utils.ChunkSlice(data.Render.Img, 1)
		firstPage = chunkedImages[0]
	} else {
		for i, image := range firstPage {
			wg.Add(1)
			image := image
			i := i
			go func() {
				defer wg.Done()
				var res, mediaRespErr = m.Client.GetServices().DownloadMedia(image)
				if mediaRespErr != nil {
					return
				}

				var contentType = mimetype.Detect(res.Body())
				if strings.Contains(contentType.String(), "audio") {
					files = append(files, discord.NewFile(fmt.Sprintf("%s.%s", strconv.Itoa(i), "mp3"), "", bytes.NewReader(res.Body())))
					return
				}

				if isSpoiler && strings.Contains(contentType.String(), "image") {
					files = append(files, discord.NewFile(fmt.Sprintf("SPOILER_%s%s", strconv.Itoa(i), contentType.Extension()), "", bytes.NewReader(res.Body())))
				} else {
					files = append(files, discord.NewFile(fmt.Sprintf("%s%s", strconv.Itoa(i), contentType.Extension()), "", bytes.NewReader(res.Body())))
				}
			}()
		}
		wg.Wait()
	}

	// Download Audio
	if downloadAudio {
		var res, mediaRespErr = m.Client.GetServices().DownloadMedia(data.Music)
		if mediaRespErr == nil {
			m.Client.Redis().Set(context.Background(), fmt.Sprintf("audio:%s", data.AwemeID), data.Music, time.Hour*24*14)
			files = append(files, discord.NewFile(fmt.Sprintf("audio.mp3"), "", bytes.NewReader(res.Body())))
		}
	}

	var paginationMessage = gox.IfString(len(chunkedImages) > 1, "Page 1 of "+strconv.Itoa(len(chunkedImages)), "")
	var tipsMessage = gox.IfString(!isFill && !downloadAudio, "\n||Tips: Use `--max` to download all images at once and `--audio` to include the audio.||", "")
	embed := response.CreateEmbed(response.ColorDiscordDark, nil, nil).
		SetTitlef(
			"**%s (%d images)**",
			data.Name,
			len(data.Render.Img),
		).
		SetFooterTextf(paginationMessage).
		SetDescription(
			fmt.Sprintf("%s\n%s", caption, tipsMessage))

	msgBuilder := discord.NewMessageCreateBuilder().
		SetContentf("**Requested by %s**", author.Mention()).
		SetMessageReferenceByID(event.MessageID).
		SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{author.ID}})

	if isFill {
		msgBuilder.SetFiles(files...)
	} else {
		if downloadAudio {
			msgBuilder.SetFiles(files...)
		}
		embed.SetImage(firstPage[0])
	}

	msgBuilder.SetEmbeds(embed.Build())

	if len(chunkedImages) > 1 {
		// Append pagination button
		msgBuilder.SetContainerComponents(
			discord.NewActionRow().AddComponents(
				discord.NewSecondaryButton("", fmt.Sprintf("/tiktok_downloader/%s/%s", author.ID.String(), "prev")).
					WithEmoji(discord.ComponentEmoji{Name: "⏮️"}),
				discord.NewDangerButton("", fmt.Sprintf("/tiktok_downloader/%s/%s", author.ID.String(), "delete")).
					WithEmoji(discord.ComponentEmoji{Name: "🗑️"}),
				discord.NewSecondaryButton("", fmt.Sprintf("/tiktok_downloader/%s/%s", author.ID.String(), "next")).
					WithEmoji(discord.ComponentEmoji{Name: "⏭️"}),
			),
		)
	}

	// Send message
	_, msgErr := event.Client().Rest().CreateMessage(event.ChannelID, msgBuilder.Build())

	if msgErr != nil {
		slog.Error("failed to send tiktok images", slog.Any("err", msgErr))
		return
	}
}

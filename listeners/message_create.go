package listeners

import (
	"bytes"
	"context"
	"fmt"
	"github.com/kakushindev/aether/services/tiktok"
	"github.com/redis/go-redis/v9"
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

func (m messageCreate) OnEvent(event *events.MessageCreate) {
	if event.Message.Author.Bot {
		return
	}

	if event.Message.Content == "" {
		return
	}

	ch, _ := event.Channel()
	botMember, _ := event.Client().Caches().Member(*event.GuildID, event.Client().ID())
	botPerms := event.Client().Caches().MemberPermissionsInChannel(ch, botMember)
	if botPerms.
		Missing(discord.PermissionSendMessages, discord.PermissionAttachFiles, discord.PermissionEmbedLinks) {
		return
	}

	rxStrict := xurls.Strict()
	url := rxStrict.FindString(event.Message.Content)

	if m.Client.GetServices().GetTikTokClient().IsTikTokPost(url) {
		processTiktok(&m, event)
		return
	}

	if regexp.MustCompile(`(?:https?:\/\/)(?:www\.)?instagram\.com\/(?:p|reel)\/([^/?#&]+).*`).MatchString(url) {
		processInstagram(&m, event, url)
		return
	}

	if regexp.MustCompile(`^http(s)?:\/\/(twitter)|(x)\.com\/(?:#!\/)?(\w+)\/status(es)?\/(\d+)`).MatchString(url) {
		processTwitter(&m, event, url)
		return
	}
}

func NewMessageCreate(client client.Client) MessageCreate {
	return &messageCreate{Client: client, userQueue: map[string]bool{}}
}

func processInstagram(m *messageCreate, event *events.MessageCreate, url string) {
	ch, _ := event.Channel()
	botMember, _ := event.Client().Caches().Member(*event.GuildID, event.Client().ID())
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

	event.Client().Rest().CreateMessage(event.ChannelID,
		discord.NewMessageCreateBuilder().
			SetContentf(strings.Replace(url, "instagram.com", "ddinstagram.com", -1)).
			SetMessageReferenceByID(event.MessageID).
			SetAllowedMentions(&discord.AllowedMentions{RepliedUser: false, Users: []snowflake.ID{authorId}}).
			Build(),
	)
}

func processTwitter(m *messageCreate, event *events.MessageCreate, url string) {
	ch, _ := event.Channel()
	botMember, _ := event.Client().Caches().Member(*event.GuildID, event.Client().ID())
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

	event.Client().Rest().CreateMessage(event.ChannelID,
		discord.NewMessageCreateBuilder().
			SetContentf(newUrl).
			SetMessageReferenceByID(event.MessageID).
			SetAllowedMentions(&discord.AllowedMentions{RepliedUser: false, Users: []snowflake.ID{authorId}}).
			Build(),
	)
}

func processTiktok(m *messageCreate, event *events.MessageCreate) {
	ch, _ := event.Channel()
	botMember, _ := event.Client().Caches().Member(*event.GuildID, event.Client().ID())
	botPerms := event.Client().Caches().MemberPermissionsInChannel(ch, botMember)

	author := event.Message.Author
	authorId := author.ID
	guild, _ := event.Guild()

	rxStrict := xurls.Strict()
	allUrls := rxStrict.FindAllString(event.Message.Content, -1)
	var tiktokUrls []string

firstLoop:
	for _, url := range allUrls {
		if len(tiktokUrls) > m.Client.GetConfig().MaxTiktokUrlPerMessage {
			break
		}

		if m.Client.GetServices().GetTikTokClient().IsTikTokPost(url) {
			// Check dupe
			for _, tiktokUrl := range tiktokUrls {
				if tiktokUrl == url {
					continue firstLoop
				}
			}

			parsedUrl, _ := url2.Parse(url)
			// Remove all queries from the url (shit trackers)
			parsedUrl.RawQuery = ""
			tiktokUrls = append(tiktokUrls, parsedUrl.String())
		}
	}

	if len(tiktokUrls) > 0 {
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
				time.Sleep(time.Second * 2)
				_, err := event.Client().Rest().UpdateMessage(event.ChannelID, event.MessageID, discord.NewMessageUpdateBuilder().
					SetFlags(discord.MessageFlagSuppressEmbeds).Build())
				if err != nil {
					slog.Warn("failed to suppress %s's embed on %s", event.MessageID.String(), guild.Name)
				}
			}()
		}

		_ = event.Client().Rest().SendTyping(event.ChannelID)
	}

	var wg sync.WaitGroup
	for _, tiktokUrl := range tiktokUrls {
		m.userQueue[authorId.String()] = true
		url := tiktokUrl
		wg.Add(1)
		go func() {
			slog.Info(fmt.Sprintf("processing %s for @%s in %s", url, author.Username, guild.Name))
			defer wg.Done()
			postId, resolveErr := m.Client.GetServices().GetTikTokClient().ResolvePostId(url)

			if resolveErr != nil {
				_, _ = event.Client().Rest().CreateMessage(event.ChannelID,
					discord.NewMessageCreateBuilder().
						AddEmbeds(
							response.CreateEmbed(
								response.ColorError,
								pointy.String(fmt.Sprintf("(%s) Couldn't resolve the post's id:\n```go\n%v```", url, resolveErr.Error())),
								pointy.Bool(true),
							).Build(),
						).
						SetMessageReferenceByID(event.MessageID).
						SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{authorId}}).
						Build(),
				)
				return
			}

			postData, respErr := m.Client.GetServices().GetTikTokClient().ResolvePost(postId)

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

			parsedData := m.Client.GetServices().GetTikTokClient().ParseRawPost(*postData)

			if parsedData.UrlType == "image" {
				m.processTikTokImages(event, parsedData)
				return
			}

			candidates := []string{
				parsedData.VideoData.HDVideoURL,
				parsedData.VideoData.VideoURL,
			}

			for _, url := range candidates {
				res, mediaRespErr := m.Client.GetServices().DownloadMedia(url)

				if mediaRespErr != nil {
					continue
				}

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

				if m.Client.GetServices().IsMediaTooLarge(guild, res.Body()) {
					if msg, boostErr := m.Client.GetServices().SendMediaToWebhook(
						discord.NewFile(fmt.Sprintf("%s.mp4", postId), "", bytes.NewReader(res.Body())),
						guild,
						author); boostErr == nil {
						_, _ = event.Client().Rest().CreateMessage(event.ChannelID,
							discord.NewMessageCreateBuilder().
								SetContentf("**Requested by %s**\n"+
									"### **[@%s](<%s>)**\n"+
									"> **❤️ `%s` • 💬 `%s` • ▶️ `%s`**\n"+
									"> %s\n"+
									"%s",
									author.Mention(),
									parsedData.Author.UniqueId,
									parsedData.Url,
									strconv.Itoa(parsedData.Statistics.DiggCount), strconv.Itoa(parsedData.Statistics.CommentCount), strconv.Itoa(parsedData.Statistics.PlayCount),
									caption,
									msg.Attachments[0].ProxyURL,
								).
								SetMessageReferenceByID(event.MessageID).
								SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{authorId}}).
								Build(),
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

				msg := discord.NewMessageCreateBuilder().
					SetFiles(discord.NewFile(fmt.Sprintf("%s.mp4", postId), "", bytes.NewReader(res.Body()))).
					SetContentf("**Requested by %s**", author.Mention()).
					SetMessageReferenceByID(event.MessageID).
					SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{authorId}}).
					AddEmbeds(
						response.CreateEmbed(response.ColorDiscordDark, nil, nil).
							SetTitlef("**@%s**", parsedData.Author.UniqueId).
							SetURL(parsedData.Url).
							SetDescription(fmt.Sprintf("%s\n\n**❤️ `%s` • 💬 `%s` • ▶️ `%s`**", caption, strconv.Itoa(parsedData.Statistics.DiggCount), strconv.Itoa(parsedData.Statistics.CommentCount), strconv.Itoa(parsedData.Statistics.PlayCount))).
							Build())

				_, _ = event.Client().Rest().CreateMessage(event.ChannelID, msg.Build())
				return
			}

			_, _ = event.Client().Rest().CreateMessage(event.ChannelID,
				discord.NewMessageCreateBuilder().
					AddEmbeds(
						response.CreateEmbed(
							response.ColorError,
							pointy.String(fmt.Sprintf("(%s) Failed to download the video", url)),
							pointy.Bool(true),
						).Build(),
					).
					SetMessageReferenceByID(event.MessageID).
					SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{authorId}}).
					Build(),
			)
		}()
	}

	wg.Wait()
	delete(m.userQueue, authorId.String())
}

func (m messageCreate) processTikTokImages(event *events.MessageCreate, data *tiktok.ParsedData) {
	var isSpoiler = strings.Contains(event.Message.Content, "--spoiler")
	var downloadAudio = strings.Contains(event.Message.Content, "--audio")
	var isFill = strings.Contains(event.Message.Content, "--fill") || strings.Contains(event.Message.Content, "--max")

	var files []*discord.File
	var author = event.Message.Author
	var caption = utils.EscapeMarkdown(data.Caption, utils.EscapeMarkdownOptions{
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
	var chunkedImages = utils.ChunkSlice(data.ImageData.Images, 9)
	var firstPage = chunkedImages[0]

	if !isFill {
		chunkedImages = utils.ChunkSlice(data.ImageData.Images, 1)
		firstPage = chunkedImages[0]
	} else {
		for i, image := range firstPage {
			wg.Add(1)
			image := image
			go func() {
				defer wg.Done()
				var res, mediaRespErr = m.Client.GetServices().DownloadMedia(image)
				if mediaRespErr != nil {
					return
				}

				var contentType = res.Header().Get("Content-Type")
				if strings.Contains(contentType, "audio") {
					files = append(files, discord.NewFile(fmt.Sprintf("%s.%s", strconv.Itoa(i), "mp3"), "", bytes.NewReader(res.Body())))
					return
				}

				if isSpoiler && strings.Contains(contentType, "image") {
					files = append(files, discord.NewFile(fmt.Sprintf("SPOILER_%s.%s", strconv.Itoa(i), strings.Split(contentType, "/")[1]), "", bytes.NewReader(res.Body())))
				} else {
					files = append(files, discord.NewFile(fmt.Sprintf("%s.%s", strconv.Itoa(i), strings.Split(contentType, "/")[1]), "", bytes.NewReader(res.Body())))
				}
			}()
		}
		wg.Wait()
	}

	// Download Audio
	if downloadAudio {
		var res, mediaRespErr = m.Client.GetServices().DownloadMedia(data.Music.PlayUrl.Uri)
		if mediaRespErr == nil {
			m.Client.Redis().Set(context.Background(), fmt.Sprintf("audio:%s", data.Id), data.Music.PlayUrl.Uri, time.Hour*24*14)
			files = append(files, discord.NewFile(fmt.Sprintf("audio.mp3"), "", bytes.NewReader(res.Body())))
		}
	}

	var paginationMessage = ""
	if len(chunkedImages) > 1 {
		paginationMessage = "Page 1 of " + strconv.Itoa(len(chunkedImages))
	}

	var tipsMessage = ""
	if !isFill && !downloadAudio {
		tipsMessage = "\n||Tips: Use `--max` to download all images at once and `--audio` to include the audio.||"
	}

	embed := response.CreateEmbed(response.ColorDiscordDark, nil, nil).
		SetTitlef(
			"**@%s (%d images)**",
			data.Author.UniqueId,
			len(data.ImageData.Images),
		).
		SetURL(data.Url).
		SetFooterTextf(paginationMessage).
		SetDescription(
			fmt.Sprintf("%s\n\n**❤️ `%s` • 💬 `%s` • ▶️ `%s`**%s", caption, strconv.Itoa(data.Statistics.DiggCount), strconv.Itoa(data.Statistics.CommentCount), strconv.Itoa(data.Statistics.PlayCount), tipsMessage))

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

		// Save to redis
		if m.Client.Redis().Exists(context.Background(), fmt.Sprintf("image:%s", data.Id)).Val() == 0 {
			for _, chunk := range chunkedImages {
				for i, image := range chunk {
					m.Client.Redis().ZAdd(context.Background(), fmt.Sprintf("image:%s", data.Id), redis.Z{
						Score:  float64(i),
						Member: image,
					})
				}
			}
			m.Client.Redis().Expire(context.Background(), fmt.Sprintf("image:%s", data.Id), time.Hour*24*14)
		}
	}

	// Send message
	_, msgErr := event.Client().Rest().CreateMessage(event.ChannelID, msgBuilder.Build())

	if msgErr != nil {
		slog.Error("failed to send tiktok images", slog.Any("err", msgErr))
		return
	}
}

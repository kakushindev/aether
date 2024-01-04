package client

import (
	"bytes"
	"fmt"
	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/snowflake/v2"
	"github.com/go-resty/resty/v2"
	"github.com/kakushindev/aether/config"
	"github.com/kakushindev/aether/response"
	"github.com/kakushindev/aether/services"
	"github.com/kakushindev/aether/utils"
	"go.openly.dev/pointy"
	"log/slog"
	"mvdan.cc/xurls/v2"
	url2 "net/url"
	"strconv"
	"sync"
	"time"
)

func (c clientImpl) GetInstance() bot.Client {
	return c.instance
}

func (c clientImpl) GetConfig() config.Config {
	return c.config
}

func (c clientImpl) GetHandler() *handler.Mux {
	return c.handler
}

func (c clientImpl) GetServices() services.Services {
	return c.services
}

func NewClient() (client Client, err error) {
	conf, err := config.NewConfig()

	if err != nil {
		return
	}

	h := handler.New()

	botClient, err := disgo.New(
		conf.DiscordToken,
		bot.WithCacheConfigOpts(
			cache.WithCaches(cache.FlagGuilds, cache.FlagChannels, cache.FlagRoles, cache.FlagMembers),
		),
		bot.WithDefaultGateway(),
		bot.WithGatewayConfigOpts(
			gateway.WithIntents(
				gateway.IntentsGuild,
				gateway.IntentGuildMessages,
				gateway.IntentMessageContent,
			),
			gateway.WithPresenceOpts(
				gateway.WithWatchingActivity("your links"),
			),
		),
	)

	if err != nil {
		return
	}

	client = &clientImpl{
		instance:  botClient,
		config:    conf,
		handler:   h,
		services:  services.NewServices(resty.New(), &conf.BoostedServerWebhook),
		userQueue: make(map[string]bool),
	}

	botClient.AddEventListeners(
		bot.NewListenerFunc(client.handleMessageCreate),
	)

	return
}

func (c clientImpl) handleMessageCreate(event *events.MessageCreate) {
	if event.Message.Author.Bot {
		return
	}

	if event.Message.Content == "" {
		return
	}

	ch, _ := event.Channel()
	botMember, _ := c.instance.Caches().Member(*event.GuildID, event.Client().ID())
	botPerms := c.instance.Caches().MemberPermissionsInChannel(ch, botMember)
	if botPerms.
		Missing(discord.PermissionSendMessages, discord.PermissionAttachFiles, discord.PermissionEmbedLinks) {
		return
	}

	go func() {
		author := event.Message.Author
		authorId := author.ID
		guild, _ := event.Guild()

		rxStrict := xurls.Strict()
		allUrls := rxStrict.FindAllString(event.Message.Content, -1)
		var tiktokUrls []string

	firstLoop:
		for _, url := range allUrls {
			if len(tiktokUrls) > c.GetConfig().MaxTiktokUrlPerMessage {
				break
			}

			if c.services.GetTikTokClient().IsTikTokPost(url) {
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
			if c.userQueue[authorId.String()] {
				_, _ = c.instance.Rest().CreateMessage(event.ChannelID,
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
					_, err := c.instance.Rest().UpdateMessage(event.ChannelID, event.MessageID, discord.NewMessageUpdateBuilder().
						SetFlags(discord.MessageFlagSuppressEmbeds).Build())
					if err != nil {
						slog.Warn("failed to suppress %s's embed on %s", event.MessageID.String(), guild.Name)
					}
				}()
			}

			_ = c.instance.Rest().SendTyping(event.ChannelID)
		}

		var wg sync.WaitGroup
		for _, tiktokUrl := range tiktokUrls {
			c.userQueue[authorId.String()] = true
			url := tiktokUrl
			wg.Add(1)
			go func() {
				slog.Info(fmt.Sprintf("processing %s for @%s in %s", url, author.Username, guild.Name))
				defer wg.Done()
				postId, resolveErr := c.services.GetTikTokClient().ResolvePostId(url)

				if resolveErr != nil {
					_, _ = c.instance.Rest().CreateMessage(event.ChannelID,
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

				postData, respErr := c.services.GetTikTokClient().ResolvePost(postId)

				if respErr != nil {
					_, _ = c.instance.Rest().CreateMessage(event.ChannelID,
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

				parsedData := c.services.GetTikTokClient().ParseRawPost(*postData)

				if parsedData.UrlType == "image" {
					_, _ = c.instance.Rest().CreateMessage(event.ChannelID,
						discord.NewMessageCreateBuilder().
							AddEmbeds(
								response.CreateEmbed(
									response.ColorError,
									pointy.String(fmt.Sprintf("(%s) Slideshow post image is **not supported** as for now.", url)),
									pointy.Bool(true),
								).Build(),
							).
							SetMessageReferenceByID(event.MessageID).
							SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{authorId}}).
							Build(),
					)
					return
				}

				candidates := []string{
					parsedData.VideoData.HDVideoURL,
					parsedData.VideoData.VideoURL,
				}

				for _, url := range candidates {
					res, mediaRespErr := c.services.DownloadMedia(url)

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

					if c.services.IsMediaTooLarge(guild, res) {
						if msg, boostErr := c.services.SendMediaToWebhook(
							discord.NewFile(fmt.Sprintf("%s.mp4", postId), "", bytes.NewReader(res.Body())),
							guild,
							author); boostErr == nil {
							_, _ = c.instance.Rest().CreateMessage(event.ChannelID,
								discord.NewMessageCreateBuilder().
									SetContentf("**Requested by %s**\n"+
										"### **[@%s](<%s>)**\n"+
										"> **❤️ `%s` • 💬 `%s` • ▶️ `%s`**\n"+
										"> %s\n"+
										"%s",
										author.Mention(),
										parsedData.Author.UniqueId,
										url,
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
							_, _ = c.instance.Rest().CreateMessage(event.ChannelID,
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
							response.CreateEmbed(response.ColorInfo, nil, nil).
								SetTitlef("**@%s**", parsedData.Author.UniqueId).
								SetURL(url).
								SetColor(0x2b2d31).
								SetDescription(fmt.Sprintf("%s\n\n**❤️ `%s` • 💬 `%s` • ▶️ `%s`**", caption, strconv.Itoa(parsedData.Statistics.DiggCount), strconv.Itoa(parsedData.Statistics.CommentCount), strconv.Itoa(parsedData.Statistics.PlayCount))).
								Build())

					_, _ = c.instance.Rest().CreateMessage(event.ChannelID, msg.Build())
					return
				}

				_, _ = c.instance.Rest().CreateMessage(event.ChannelID,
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
				return
			}()
		}

		wg.Wait()
		delete(c.userQueue, authorId.String())
	}()
	return
}

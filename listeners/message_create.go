package listeners

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/kakushindev/aether/client"
	"github.com/kakushindev/aether/delivery"
	"github.com/kakushindev/aether/links"
	"github.com/kakushindev/aether/response"
	"github.com/kakushindev/aether/services"
	"mvdan.cc/xurls/v2"
)

// maxTweets is the number of links Discord embeds per message.
const maxTweets = 5

var urlPattern = xurls.Strict()

// Messages replies to links in guild messages.
type Messages struct {
	client client.Client
	embeds *embedSuppressor
	// busy holds the IDs of users with a running download.
	busy sync.Map
}

func NewMessages(c client.Client) *Messages {
	return &Messages{
		client: c,
		embeds: newEmbedSuppressor(delivery.Timeout+time.Minute, func(message discord.Message) {
			// Other flags have to be kept, changing them on someone else's message is forbidden.
			update := discord.NewMessageUpdate().WithFlags(message.Flags.Add(discord.MessageFlagSuppressEmbeds))
			if _, err := c.GetInstance().Rest.UpdateMessage(message.ChannelID, message.ID, update); err != nil {
				slog.Warn("failed to suppress embeds", slog.String("message", message.ID.String()), slog.Any("err", err))
			}
		}),
	}
}

func (m *Messages) OnUpdate(event *events.GuildMessageUpdate) {
	m.embeds.Update(event.Message)
}

func (m *Messages) OnCreate(event *events.GuildMessageCreate) {
	if event.Message.Author.Bot {
		return
	}

	conf := m.client.GetConfig()
	tweets, posts := findLinks(event.Message.Content, conf.MaxTiktokUrlPerMessage, conf.MaxInstagramUrlPerMessage)
	if len(tweets) == 0 && len(posts) == 0 {
		return
	}

	channel, ok := event.Channel()
	if !ok {
		return
	}
	self, ok := event.Client().Caches.SelfMember(event.GuildID)
	if !ok {
		slog.Warn("failed to get bot member from cache")
		return
	}
	permissions := event.Client().Caches.MemberPermissionsInChannel(channel, self)
	if permissions.Missing(discord.PermissionSendMessages, discord.PermissionAttachFiles, discord.PermissionEmbedLinks) {
		return
	}

	// Events are handled in order, so watching here can't miss the update that adds the embeds.
	if permissions.Has(discord.PermissionManageMessages) {
		m.embeds.Watch(event.Message)
	}
	go m.reply(event, tweets, posts)
}

// findLinks returns the unique tweets and downloadable posts in content.
func findLinks(content string, maxTikTok int, maxInstagram int) (tweets []links.Link, posts []links.Link) {
	remaining := map[links.Platform]int{
		links.Twitter:   maxTweets,
		links.TikTok:    maxTikTok,
		links.Instagram: maxInstagram,
	}
	seen := map[string]bool{}
	for _, raw := range urlPattern.FindAllString(content, -1) {
		link, ok := links.Parse(raw)
		if !ok || seen[link.URL] || remaining[link.Platform] == 0 {
			continue
		}
		seen[link.URL] = true
		remaining[link.Platform]--
		if link.Platform == links.Twitter {
			tweets = append(tweets, link)
		} else {
			posts = append(posts, link)
		}
	}
	return tweets, posts
}

// reply answers all links and hides the original embeds if every one of them got a replacement.
func (m *Messages) reply(event *events.GuildMessageCreate, tweets []links.Link, posts []links.Link) {
	ctx, cancel := context.WithTimeout(context.Background(), delivery.Timeout)
	defer cancel()

	var failed atomic.Bool
	var wg sync.WaitGroup
	if len(tweets) > 0 {
		wg.Go(func() {
			if !m.replyTweets(ctx, event, tweets) {
				failed.Store(true)
			}
		})
	}
	if len(posts) > 0 {
		wg.Go(func() {
			if !m.replyPosts(ctx, event, posts) {
				failed.Store(true)
			}
		})
	}
	wg.Wait()

	if failed.Load() {
		m.embeds.Cancel(event.MessageID)
	} else {
		m.embeds.Replied(event.MessageID)
	}
}

func (m *Messages) replyTweets(ctx context.Context, event *events.GuildMessageCreate, tweets []links.Link) bool {
	for i, tweet := range tweets {
		if tweet.Handle != "" {
			continue
		}
		handle, err := m.client.GetServices().Twitter.Handle(ctx, tweet.ID)
		if err != nil {
			slog.Warn("failed to look up tweet author", slog.String("url", tweet.URL), slog.Any("err", err))
			continue
		}
		tweets[i].Handle = handle
	}
	return send(ctx, event, discord.NewMessageCreate().WithContent(response.Tweets(tweets)))
}

func (m *Messages) replyPosts(ctx context.Context, event *events.GuildMessageCreate, posts []links.Link) bool {
	author := event.Message.Author.ID
	if _, running := m.busy.LoadOrStore(author, true); running {
		send(ctx, event, discord.NewMessageCreateV2(response.Busy()))
		return false
	}
	defer m.busy.Delete(author)

	if err := event.Client().Rest.SendTyping(event.ChannelID, rest.WithCtx(ctx)); err != nil {
		slog.Warn("failed to send typing indicator", slog.Any("err", err))
	}

	var failed atomic.Bool
	var wg sync.WaitGroup
	for _, link := range posts {
		wg.Go(func() {
			if !m.replyPost(ctx, event, link, author) {
				failed.Store(true)
			}
		})
	}
	wg.Wait()
	return !failed.Load()
}

func (m *Messages) replyPost(ctx context.Context, event *events.GuildMessageCreate, link links.Link, author snowflake.ID) bool {
	limit := services.UploadLimit(discord.PremiumTierNone)
	if guild, ok := event.Guild(); ok {
		limit = services.UploadLimit(guild.PremiumTier)
	}

	message, err := delivery.Build(ctx, m.client.GetServices(), delivery.Request{
		Link:      link,
		Options:   delivery.ParseOptions(event.Message.Content),
		Requester: author,
		Limit:     limit,
	})
	if err != nil {
		slog.Error("failed to download post", slog.String("url", link.URL), slog.Any("err", err))
		// The download may have used up ctx.
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if link.Platform == links.Instagram {
			return send(ctx, event, discord.NewMessageCreate().WithContent(response.InstagramEmbed(link)))
		}
		send(ctx, event, discord.NewMessageCreateV2(delivery.ErrorNotice(link, err)))
		return false
	}
	defer message.Close()
	return send(ctx, event, discord.NewMessageCreateV2(message.Container).WithFiles(message.Files...))
}

// send replies silently, the author already knows about their own link.
func send(ctx context.Context, event *events.GuildMessageCreate, message discord.MessageCreate) bool {
	message = message.
		WithMessageReferenceByID(event.MessageID).
		WithAllowedMentions(&discord.AllowedMentions{Parse: []discord.AllowedMentionType{}}).
		AddFlags(discord.MessageFlagSuppressNotifications)
	if _, err := event.Client().Rest.CreateMessage(event.ChannelID, message, rest.WithCtx(ctx)); err != nil {
		slog.Error("failed to reply", slog.String("message", event.MessageID.String()), slog.Any("err", err))
		return false
	}
	return true
}

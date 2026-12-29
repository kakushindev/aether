// Package response defines how the bot's messages look.
package response

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/kakushindev/aether/links"
	"github.com/kakushindev/aether/media"
	"github.com/kakushindev/aether/utils"
)

const (
	colorInfo    = 0x3e9f85
	colorError   = 0xc75a5a
	colorWarning = 0xe8dcbf
)

// Discord allows 4000 characters of text per message, and escaping can double the caption.
const maxCaption = 1500

var platforms = map[links.Platform]struct {
	name  string
	color int
}{
	links.TikTok:    {"TikTok", 0xfe2c55},
	links.Instagram: {"Instagram", 0xe1306c},
	links.YouTube:   {"YouTube Shorts", 0xff0033},
}

// Tweets links every tweet to its author and to FxTwitter, whose links Discord embeds.
func Tweets(tweets []links.Link) string {
	lines := make([]string, len(tweets))
	for i, tweet := range tweets {
		parts := []string{fmt.Sprintf("[Tweet](<%s>)", tweet.URL)}
		if tweet.Handle != "" {
			parts = append(parts, fmt.Sprintf("[@%s](<https://x.com/%s>)", utils.EscapeMarkdown(tweet.Handle), tweet.Handle))
		}
		parts = append(parts, fmt.Sprintf("[FxTwitter](https://fxtwitter.com/i/status/%s)", tweet.ID))
		lines[i] = strings.Join(parts, " • ")
	}
	return strings.Join(lines, "\n")
}

// InstagramEmbed hands a post that couldn't be downloaded to an embed fixer.
func InstagramEmbed(link links.Link) string {
	return fmt.Sprintf("[Instagram](<%s>) • [InstaFix](https://eeinstagram.com/p/%s/)", link.URL, link.ID)
}

// PostView is a downloaded page of a post.
type PostView struct {
	Post    *media.Post
	Gallery []discord.MediaGalleryItem
	// Audio is an attachment:// URL, or empty.
	Audio   string
	Page    int
	Pages   int
	Skipped int
	Buttons []discord.ActionRowSubComponent
}

// Post shows the media of a post with its author, caption and statistics.
func Post(view PostView) discord.ContainerComponent {
	post := view.Post
	platform := platforms[post.Link.Platform]

	header := fmt.Sprintf("[%s](%s)", platform.name, post.Link.URL)
	if post.AuthorURL != "" {
		header += fmt.Sprintf(" • [%s](%s)", utils.EscapeMarkdown(post.Author), post.AuthorURL)
	} else if post.Author != "" {
		header += " • " + utils.EscapeMarkdown(post.Author)
	}
	if caption := strings.TrimSpace(post.Caption); caption != "" {
		header += "\n" + utils.EscapeMarkdown(truncate(caption, maxCaption))
	}

	container := discord.NewContainer(
		discord.NewTextDisplay(header),
		discord.NewMediaGallery(view.Gallery...),
	).WithAccentColor(platform.color)
	if view.Audio != "" {
		container = container.AddComponents(discord.FileComponent{File: discord.UnfurledMediaItem{URL: view.Audio}})
	}
	if footer := footer(view); footer != "" {
		container = container.AddComponents(discord.NewTextDisplay("-# " + footer))
	}
	return container.AddComponents(discord.NewActionRow(view.Buttons...))
}

func footer(view PostView) string {
	var parts []string
	for _, stat := range []struct {
		icon  string
		count int64
	}{{"❤️", view.Post.Likes}, {"💬", view.Post.Comments}, {"▶️", view.Post.Views}} {
		if stat.count > 0 {
			parts = append(parts, stat.icon+" "+compact(stat.count))
		}
	}
	if view.Pages > 1 {
		parts = append(parts, fmt.Sprintf("Page %d of %d", view.Page+1, view.Pages))
	}
	if view.Skipped > 0 {
		parts = append(parts, skipped(view.Skipped, view.Skipped+len(view.Gallery)))
	}
	return strings.Join(parts, " • ")
}

func compact(n int64) string {
	for _, unit := range []struct {
		size   int64
		suffix string
	}{{1_000_000_000, "B"}, {1_000_000, "M"}, {1_000, "K"}} {
		if n >= unit.size {
			// Cut instead of rounding, so 999,999 doesn't become 1000K.
			tenths := n / (unit.size / 10)
			return strings.TrimSuffix(fmt.Sprintf("%d.%d", tenths/10, tenths%10), ".0") + unit.suffix
		}
	}
	return strconv.FormatInt(n, 10)
}

func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return strings.TrimSpace(string(runes[:limit])) + "…"
}

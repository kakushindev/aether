package response

import (
	"fmt"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/kakushindev/aether/links"
)

// Everything the bot says itself lives in this file, so that it keeps one voice: Aether, the Traveler.
// He speaks in first person, calmly and briefly, with dry humour. The title carries the character,
// the text below it plainly states what happened and what to do next.

const (
	Presence = "for your links"

	PingDescription     = "See if I'm around"
	DownloadDescription = "Send me to fetch a post"
	TikTokDescription   = "I'll fetch a TikTok video or slideshow"
	TikTokURL           = "Link to the TikTok post"
	ShortsDescription   = "I'll fetch a YouTube Shorts video"
	ShortsURL           = "Link to the YouTube Shorts video"
)

func Pong(api time.Duration, gateway time.Duration) discord.ContainerComponent {
	return notice(colorInfo, "I'm here.",
		fmt.Sprintf("API `%d ms` • Gateway `%d ms`", api.Milliseconds(), gateway.Milliseconds()))
}

func Busy() discord.ContainerComponent {
	return notice(colorWarning, "One commission at a time.",
		"I'm still fetching your last links. Send this one again once I'm back.")
}

func UnknownLink(expected links.Platform) discord.ContainerComponent {
	return notice(colorError, "This isn't on my map.",
		fmt.Sprintf("I need a link to a %s post.", platforms[expected].name))
}

func NotYours() discord.ContainerComponent {
	return notice(colorError, "This one isn't yours.",
		"Only the person who shared the link can use these buttons.")
}

func NotFound(link links.Link) discord.ContainerComponent {
	return failure(link, "I came back empty-handed.",
		"The post may be private, deleted, or region locked. We can try again later.")
}

func TooLarge(link links.Link) discord.ContainerComponent {
	return failure(link, "Too heavy, even for my bag.",
		"The file is over the upload limit here.")
}

func TimedOut(link links.Link) discord.ContainerComponent {
	return failure(link, "The road was longer than I thought.",
		"The download took too long. We can try again later.")
}

func skipped(count int, total int) string {
	return fmt.Sprintf("I couldn't bring back %d of %d files", count, total)
}

func failure(link links.Link, title string, text string) discord.ContainerComponent {
	return notice(colorError, title, fmt.Sprintf("%s\n[%s](%s)", text, platforms[link.Platform].name, link.URL))
}

func notice(color int, title string, text string) discord.ContainerComponent {
	return discord.NewContainer(
		discord.NewTextDisplayf("**%s**\n%s", title, text),
	).WithAccentColor(color)
}

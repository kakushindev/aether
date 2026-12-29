// Package links recognises the social media URLs the bot reacts to.
package links

import (
	"net/url"
	"regexp"
	"strings"
)

type Platform string

const (
	Twitter   Platform = "twitter"
	TikTok    Platform = "tiktok"
	Instagram Platform = "instagram"
	YouTube   Platform = "youtube"
)

// Link is a recognised post URL, stripped of tracking parameters.
type Link struct {
	Platform Platform
	// ID is empty for TikTok share links (vm.tiktok.com), which only resolve through a redirect.
	ID string
	// Handle is the author's username without the @, when the URL carries it.
	Handle string
	URL    string
}

var (
	tweetPath     = regexp.MustCompile(`^/(?:i/web|(\w{1,15}))/status(?:es)?/(\d+)`)
	tiktokPath    = regexp.MustCompile(`^/@([\w.-]*)/(?:video|photo)/(\d+)`)
	tiktokShare   = regexp.MustCompile(`^/t/\w+`)
	shortPath     = regexp.MustCompile(`^/\w+`)
	instagramPath = regexp.MustCompile(`^/(?:[\w.]+/)?(?:reels?|p|tv)/([\w-]+)`)
	shortsPath    = regexp.MustCompile(`^/shorts/([\w-]{11})`)
)

// Parse reports whether raw points to a supported post.
func Parse(raw string) (Link, bool) {
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return Link{}, false
	}

	host := strings.ToLower(u.Hostname())
	for _, prefix := range []string{"www.", "m.", "mobile."} {
		host = strings.TrimPrefix(host, prefix)
	}

	switch host {
	case "x.com", "twitter.com":
		if m := tweetPath.FindStringSubmatch(u.Path); m != nil {
			handle := m[1]
			if handle == "i" {
				handle = ""
			}
			return Link{Twitter, m[2], handle, "https://x.com/" + orDefault(handle, "i") + "/status/" + m[2]}, true
		}
	case "tiktok.com":
		if m := tiktokPath.FindStringSubmatch(u.Path); m != nil {
			return Link{TikTok, m[2], m[1], "https://www.tiktok.com/@" + orDefault(m[1], "_") + "/video/" + m[2]}, true
		}
		if path := tiktokShare.FindString(u.Path); path != "" {
			return Link{Platform: TikTok, URL: "https://www.tiktok.com" + path}, true
		}
	case "vm.tiktok.com", "vt.tiktok.com":
		if path := shortPath.FindString(u.Path); path != "" {
			return Link{Platform: TikTok, URL: "https://" + host + path}, true
		}
	case "instagram.com":
		// /reels/audio/<id> is a sound page, not a post.
		if m := instagramPath.FindStringSubmatch(u.Path); m != nil && m[1] != "audio" {
			return ByID(Instagram, m[1]), true
		}
	case "youtube.com":
		if m := shortsPath.FindStringSubmatch(u.Path); m != nil {
			return ByID(YouTube, m[1]), true
		}
	}
	return Link{}, false
}

// ByID rebuilds the link of a downloadable post from its ID.
func ByID(platform Platform, id string) Link {
	link := Link{Platform: platform, ID: id}
	switch platform {
	case TikTok:
		// TikTok resolves posts by ID alone, whatever the username says.
		link.URL = "https://www.tiktok.com/@_/video/" + id
	case Instagram:
		link.URL = "https://www.instagram.com/p/" + id + "/"
	case YouTube:
		link.URL = "https://www.youtube.com/shorts/" + id
	}
	return link
}

func orDefault(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

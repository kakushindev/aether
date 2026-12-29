package listeners

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/disgoorg/disgo/discord"
)

func TestFindLinks(t *testing.T) {
	if tweets, posts := findLinks("no links, just text", 3, 3); tweets != nil || posts != nil {
		t.Errorf("plain text gave %v, %v", tweets, posts)
	}

	tweets, posts := findLinks(`https://x.com/a/status/1 https://x.com/a/status/1?s=19 https://twitter.com/b/status/2
https://example.com https://vm.tiktok.com/A https://vm.tiktok.com/B https://vm.tiktok.com/C
https://www.instagram.com/p/abc/ https://www.youtube.com/shorts/SXHMnicI6Pg`, 2, 3)
	if len(tweets) != 2 || tweets[0].ID != "1" || tweets[1].ID != "2" {
		t.Errorf("tweets = %+v", tweets)
	}
	if len(posts) != 3 || posts[1].URL != "https://vm.tiktok.com/B" || posts[2].ID != "abc" {
		t.Errorf("posts = %+v", posts)
	}
}

func TestEmbedSuppressor(t *testing.T) {
	plain := discord.Message{ID: 1}
	embedded := discord.Message{ID: 1, Embeds: []discord.Embed{{Title: "tweet"}}}

	tests := map[string]struct {
		steps func(s *embedSuppressor)
		want  int
	}{
		"embed after reply":  {func(s *embedSuppressor) { s.Watch(plain); s.Replied(1); s.Update(embedded) }, 1},
		"embed before reply": {func(s *embedSuppressor) { s.Watch(plain); s.Update(embedded); s.Replied(1) }, 1},
		"embed on creation":  {func(s *embedSuppressor) { s.Watch(embedded); s.Replied(1) }, 1},
		"later updates":      {func(s *embedSuppressor) { s.Watch(embedded); s.Replied(1); s.Update(embedded) }, 1},
		"no embed":           {func(s *embedSuppressor) { s.Watch(plain); s.Replied(1); s.Update(plain) }, 0},
		"failed reply":       {func(s *embedSuppressor) { s.Watch(plain); s.Cancel(1); s.Update(embedded) }, 0},
		"expired": {func(s *embedSuppressor) {
			s.Watch(plain)
			s.Replied(1)
			time.Sleep(2 * time.Minute)
			s.Update(embedded)
		}, 0},
		"unwatched": {func(s *embedSuppressor) { s.Update(embedded) }, 0},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := make(chan discord.Message, 5)
				s := newEmbedSuppressor(time.Minute, func(message discord.Message) { calls <- message })
				test.steps(s)
				synctest.Wait()
				if len(calls) != test.want {
					t.Errorf("suppressed %d times, want %d", len(calls), test.want)
				}
			})
		})
	}
}

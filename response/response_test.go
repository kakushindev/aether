package response

import (
	"testing"

	"github.com/kakushindev/aether/links"
)

func TestTweets(t *testing.T) {
	tweet, _ := links.Parse("https://x.com/KamiKoi_EN/status/2137488740411224254?s=19")
	anonymous, _ := links.Parse("https://x.com/i/status/12")
	want := `[Tweet](<https://x.com/KamiKoi_EN/status/2137488740411224254>) • [@KamiKoi\_EN](<https://x.com/KamiKoi_EN>) • [FxTwitter](https://fxtwitter.com/i/status/2137488740411224254)
[Tweet](<https://x.com/i/status/12>) • [FxTwitter](https://fxtwitter.com/i/status/12)`
	if got := Tweets([]links.Link{tweet, anonymous}); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestCompact(t *testing.T) {
	for n, want := range map[int64]string{999: "999", 1000: "1K", 35500: "35.5K", 161900: "161.9K", 999_999: "999.9K", 7_714_033: "7.7M"} {
		if got := compact(n); got != want {
			t.Errorf("compact(%d) = %s, want %s", n, got, want)
		}
	}
}

package links

import "testing"

func TestParse(t *testing.T) {
	tests := map[string]Link{
		"https://x.com/KamiKoi_EN/status/2137488740411224254?s=19":     {Twitter, "2137488740411224254", "KamiKoi_EN", "https://x.com/KamiKoi_EN/status/2137488740411224254"},
		"https://mobile.twitter.com/a/statuses/12/photo/1":             {Twitter, "12", "a", "https://x.com/a/status/12"},
		"https://x.com/i/status/12":                                    {Twitter, "12", "", "https://x.com/i/status/12"},
		"https://x.com/i/web/status/12":                                {Twitter, "12", "", "https://x.com/i/status/12"},
		"https://www.tiktok.com/@scout2015/video/6718335390845095173?": {TikTok, "6718335390845095173", "scout2015", "https://www.tiktok.com/@scout2015/video/6718335390845095173"},
		"https://tiktok.com/@a.b-c/photo/7240568259186019630":          {TikTok, "7240568259186019630", "a.b-c", "https://www.tiktok.com/@a.b-c/video/7240568259186019630"},
		"https://vm.tiktok.com/ZMabc123/?x=1":                          {TikTok, "", "", "https://vm.tiktok.com/ZMabc123"},
		"https://www.tiktok.com/t/ZTabc/":                              {TikTok, "", "", "https://www.tiktok.com/t/ZTabc"},
		"https://www.instagram.com/reels/Chunk8-jurw/?igsh=x":          {Instagram, "Chunk8-jurw", "", "https://www.instagram.com/p/Chunk8-jurw/"},
		"https://instagram.com/some.user/p/BoHk1haB5tM":                {Instagram, "BoHk1haB5tM", "", "https://www.instagram.com/p/BoHk1haB5tM/"},
		"youtube.com/shorts/SXHMnicI6Pg?feature=share":                 {YouTube, "SXHMnicI6Pg", "", "https://www.youtube.com/shorts/SXHMnicI6Pg"},
	}
	for raw, want := range tests {
		if got, ok := Parse(raw); !ok || got != want {
			t.Errorf("Parse(%q) = %+v, %v, want %+v", raw, got, ok, want)
		}
	}

	for _, raw := range []string{
		"https://x.com/KamiKoi_EN",
		"https://notx.com/a/status/12",
		"https://x.com.evil.example/a/status/12",
		"https://example.com/?u=https://x.com/a/status/12",
		"ftp://x.com/a/status/12",
		"https://www.tiktok.com/@scout2015",
		"https://www.tiktok.com/explore",
		"https://www.instagram.com/reels/audio/123/",
		"https://www.instagram.com/instagram/",
		"https://www.youtube.com/watch?v=SXHMnicI6Pg",
	} {
		if got, ok := Parse(raw); ok {
			t.Errorf("Parse(%q) = %+v, want no match", raw, got)
		}
	}
}

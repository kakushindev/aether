package tiktok

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/kakushindev/aether/links"
	"github.com/kakushindev/aether/media"
	"github.com/kakushindev/aether/services/ytdlp"
)

func TestParseTikwm(t *testing.T) {
	c := &Client{http: http.DefaultClient}
	link := links.ByID(links.TikTok, "42")

	video, err := c.parseTikwm([]byte(`{"id":"42","title":"hi","play":"https://cdn/v.mp4","music":"https://cdn/a.mp3","author":{"unique_id":"scout"}}`), link)
	if err != nil {
		t.Fatal(err)
	}
	if len(video.Items) != 1 || video.Audio != nil || video.Link.URL != "https://www.tiktok.com/@scout/video/42" {
		t.Errorf("video = %+v", video)
	}

	// tikwm puts the soundtrack into play for slideshows.
	slides, err := c.parseTikwm([]byte(`{"id":"42","play":"https://cdn/a.mp3","music":"https://cdn/a.mp3","images":["https://cdn/1.jpg","https://cdn/2.jpg"],"author":{"unique_id":"scout"}}`), link)
	if err != nil {
		t.Fatal(err)
	}
	if len(slides.Items) != 2 || slides.Audio == nil || slides.Link.URL != "https://www.tiktok.com/@scout/photo/42" {
		t.Errorf("slides = %+v", slides)
	}

	if post, err := c.parseTikwm([]byte(`{"id":"7548800215399124230","play":"https://cdn/v.mp4"}`), link); err == nil {
		t.Errorf("accepted an unrelated post: %+v", post)
	}
}

func TestVideoFallback(t *testing.T) {
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/expired" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte("tikwm"))
	}))
	defer host.Close()

	// Stands in for yt-dlp: describes a video with -J, otherwise writes it to the -o template.
	working := `#!/bin/sh
case "$*" in *" -J "*) echo '{"uploader":"scout","formats":[{"vcodec":"h264"}]}'; exit;; esac
while [ "$1" != "-o" ]; do shift; done
path="${2%.*}.mp4"
printf ytdlp > "$path"
echo "$path"
`
	tests := map[string]struct {
		path, script string
		limit        int64
		want         string
		wantErr      error
	}{
		"tikwm works":          {"/ok", "#!/bin/sh\nexit 1\n", 100, "tikwm", nil},
		"tikwm link expired":   {"/expired", working, 100, "ytdlp", nil},
		"too large, both fail": {"/ok", "#!/bin/sh\nexit 1\n", 3, "", media.ErrTooLarge},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "yt-dlp")
			if err := os.WriteFile(bin, []byte(test.script), 0o755); err != nil {
				t.Fatal(err)
			}
			c := &Client{http: host.Client(), ytdlp: ytdlp.New(bin, host.Client())}

			path, err := c.video(links.ByID(links.TikTok, "42"), host.URL+test.path)(t.Context(), filepath.Join(dir, "01"), test.limit)
			if test.wantErr != nil {
				if !errors.Is(err, test.wantErr) {
					t.Errorf("err = %v, want %v", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(path); string(got) != test.want {
				t.Errorf("got the video of %q, want %q", got, test.want)
			}
		})
	}
}

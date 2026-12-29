package tiktok

import (
	"net/http"
	"testing"

	"github.com/kakushindev/aether/links"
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

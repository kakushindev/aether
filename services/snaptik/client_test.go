package snaptik

import (
	"github.com/go-resty/resty/v2"
	"testing"
)

func TestSnaptikClient_FetchTiktok(t *testing.T) {
	c := resty.New()
	client := NewSnaptik(c)

	res, err := client.FetchTiktok("https://www.tiktok.com/@yorigami023/photo/7414726658910948613")
	if err != nil {
		t.Error(err)
	}

	t.Log(res)
}

func TestSnaptikClient_FetchFacebook(t *testing.T) {
	c := resty.New()
	client := NewSnaptik(c)

	res, err := client.FetchFacebook("https://www.facebook.com/watch?v=910662577645714")
	if err != nil {
		t.Error(err)
	}

	t.Log(res)
}

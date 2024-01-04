package youtube

import (
	"github.com/dlclark/regexp2"
	"github.com/go-resty/resty/v2"
	"github.com/kkdai/youtube/v2"
	"go.openly.dev/pointy"
)

var ShortsPattern = regexp2.MustCompile("^(?:http:\\/\\/|https:\\/\\/|)(?:www\\.|)youtube\\.com\\/shorts\\/(.+)", 0)

type Client interface {
	ResolveVideo(id string) (*youtube.Video, error)
	ResolveShortId(url string) *string
	IsShortsVideo(url string) bool
	GetResolver() *youtube.Client
}

type youtubeClient struct {
	client   *resty.Client
	ytClient youtube.Client
}

func (y youtubeClient) GetResolver() *youtube.Client {
	return &y.ytClient
}

func (y youtubeClient) ResolveShortId(url string) *string {
	if res, err := ShortsPattern.FindStringMatch(url); err == nil && res != nil && len(res.Groups()) > 0 {
		return pointy.String(res.Groups()[0].String())
	}

	return nil
}

func (y youtubeClient) IsShortsVideo(url string) bool {
	if res, err := ShortsPattern.MatchString(url); err == nil {
		return res
	}
	return false
}

func (y youtubeClient) ResolveVideo(id string) (vid *youtube.Video, err error) {
	vid, err = y.ytClient.GetVideo(id)
	if err != nil {
		return
	}

	return
}

func NewYouTubeClient(httpClient *resty.Client) Client {
	return &youtubeClient{
		client:   httpClient,
		ytClient: youtube.Client{},
	}
}

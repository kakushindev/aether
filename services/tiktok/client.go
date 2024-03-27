package tiktok

import (
	"errors"
	"fmt"
	"github.com/corpix/uarand"
	"github.com/dlclark/regexp2"
	"github.com/go-resty/resty/v2"
)

var MobilePattern = regexp2.MustCompile(`^(?:https?:\/\/)?(?:vm|vt|www).tiktok.com\/(?:t\/\w+|\w+)`, 0)
var VideoPattern = regexp2.MustCompile(`^(?:http:\/\/|https:\/\/|)(?:www\.|m\.|)tiktok\.com\/(@.+)\/(?:video|photo)\/([0-9]+)`, 0)

type Client interface {
	// ResolvePost resolves the given post id and returns the raw data
	ResolvePost(id string) (*RawAweme, error)
	// ResolvePostId resolves the given url and returns the post id
	ResolvePostId(url string) (string, error)
	// ParseRawPost parses the given raw data and returns the parsed data
	ParseRawPost(raw RawAweme) *ParsedData
	// IsTikTokPost checks if the given url is a TikTok post
	IsTikTokPost(url string) bool
}

type tiktokClient struct {
	client *resty.Client
}

func (t *tiktokClient) IsTikTokPost(url string) bool {
	if res, err := MobilePattern.MatchString(url); err == nil {
		if res2, err := VideoPattern.MatchString(url); err == nil && res2 {
			return res2
		}

		return res
	}

	return false
}

func getVideoPatternResult(url string) []regexp2.Group {
	if match, err := VideoPattern.FindStringMatch(url); err == nil && match != nil {
		return match.Groups()
	}
	return []regexp2.Group{}
}

func (t *tiktokClient) ResolvePost(id string) (rawAweme *RawAweme, err error) {
	response, err := t.client.R().
		SetHeader("User-Agent", "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Mobile Safari/537.36").
		SetResult(&APIResponse{}).
		SetQueryParams(map[string]string{
			"aweme_id":        id,
			"iid":             "7318518857994389254",
			"device_id":       "7318517321748022790",
			"channel":         "googleplay",
			"app_name":        "musical_ly",
			"version_code":    "300904",
			"device_platform": "android",
			"device_type":     "ASUS_Z01QD",
			"os_version":      "9",
		}).
		Get("https://api22-normal-c-alisg.tiktokv.com/aweme/v1/feed/")

	if err != nil {
		return
	}

	var result = response.Result().(*APIResponse)
	if len(result.AwemeList) == 0 {
		err = errors.New("aweme_list is empty")
		return
	}

	for _, aweme := range result.AwemeList {
		if aweme.AwemeId == id {
			rawAweme = &aweme
			break
		}
	}

	if rawAweme == nil {
		err = errors.New("no post matched")
		return
	}

	return

}

func (t *tiktokClient) ResolvePostId(url string) (finalId string, err error) {
	if videoPatternRes := getVideoPatternResult(url); len(videoPatternRes) > 0 {
		finalId = videoPatternRes[2].String()
		return
	}

	if mobilePatternResult, _ := MobilePattern.FindStringMatch(url); mobilePatternResult.Length > 0 {
		if res, respErr := t.client.R().
			SetHeader("User-Agent", uarand.GetRandom()).
			Head(url); err == nil {
			if videoPatternRes := getVideoPatternResult(res.RawResponse.Request.URL.String()); len(videoPatternRes) > 0 {
				finalId = videoPatternRes[2].String()
				err = nil
				return
			}

			err = errors.New("Bad url received from redirect response: " + res.RawResponse.Request.URL.String())
			return
		} else {
			err = respErr
			return
		}
	}

	err = errors.New("invalid url provided")
	return
}

func (t *tiktokClient) ParseRawPost(data RawAweme) (parsedData *ParsedData) {
	var url string
	urlDict := map[int]string{
		0:   "video",
		51:  "video",
		55:  "video",
		58:  "video",
		61:  "video",
		150: "image",
	}

	urlType, ok := urlDict[data.AwemeType]
	if ok == false {
		urlType = "video"
		url = fmt.Sprintf("https://www.tiktok.com/@%s/video/%s", data.Author.UniqueId, data.AwemeId)
	} else {
		url = fmt.Sprintf("https://www.tiktok.com/@%s/photo/%s", data.Author.UniqueId, data.AwemeId)
	}

	parsedData = &ParsedData{
		Id:         data.AwemeId,
		Url:        url,
		Caption:    data.Desc,
		CreateTime: int64(data.CreateTime),
		Author:     data.Author,
		Music:      data.Music,
		Statistics: data.Statistics,
		CoverData: &ParsedCoverData{
			Cover:        data.Video.Cover,
			OriginCover:  data.Video.OriginCover,
			DynamicCover: data.Video.DynamicCover,
		},
		Hashtags:  data.TextExtra,
		UrlType:   urlType,
		VideoData: nil,
		ImageData: nil,
	}

	if parsedData.UrlType == "video" {
		wmURL := data.Video.DownloadAddr.UrlList[0]
		parsedData.VideoData = &ParsedVideoData{
			WmVideoURL:   wmURL,
			HDWmVideoURL: wmURL,
			HDVideoURL:   data.Video.PlayAddr.UrlList[0],
			VideoURL:     data.Video.BitRate[0].PlayAddr.UrlList[0],
		}
	} else if parsedData.UrlType == "image" {
		var images []string
		var wmImages []string

		for i := 0; i < len(data.ImagePostInfo.Images); i++ {
			images = append(images, data.ImagePostInfo.Images[i].DisplayImage.UrlList[0])
			wmImages = append(wmImages, data.ImagePostInfo.Images[i].OwnerWatermarkImage.UrlList[0])
		}
		parsedData.ImageData = &ParsedImageData{
			WMImages: wmImages,
			Images:   images,
		}
	}

	return
}

func NewTikTokService(restyClient *resty.Client) Client {
	return &tiktokClient{restyClient}
}

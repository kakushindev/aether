package instagram

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
)

type ParsedData struct {
	Id           string  `json:"id"`
	Url          string  `json:"url"`
	Caption      string  `json:"caption"`
	Media        []Media `json:"media"`
	LikeCount    int     `json:"like_count"`
	CommentCount int     `json:"comment_count"`
	Owner        Owner   `json:"owner"`
	// Reels only
	ViewCount *int `json:"view_count"`
	PlayCount *int `json:"play_count"`
}

type Media struct {
	IsVideo bool   `json:"is_video"`
	Url     string `json:"url"`
}

type ToReadableMessageOpts struct {
	Author             discord.User
	AttachmentUrl      *string
	Files              *[]*discord.File
	MessageReference   snowflake.ID
	Data               *ParsedData
	CurrentPage        *int
	TotalPages         *int
	AppendFilesOnEmbed *bool
}

type RawResponse struct {
	Data       *Data `json:"data"`
	Extensions struct {
		IsFinal bool `json:"is_final"`
	} `json:"extensions"`
	Status string `json:"status"`
}

type Owner struct {
	ID            string `json:"id"`
	ProfilePicURL string `json:"profile_pic_url"`
	Username      string `json:"username"`
	FullName      string `json:"full_name"`
}

type Data struct {
	ShortcodeMedia struct {
		Typename           string              `json:"__typename"`
		ID                 string              `json:"id"`
		Shortcode          string              `json:"shortcode"`
		Dimensions         *Dimensions         `json:"dimensions"`
		IsVideo            bool                `json:"is_video"`
		DisplayResources   []*DisplayResources `json:"display_resources"`
		EdgeMediaToCaption struct {
			Edges []struct {
				Node struct {
					CreatedAt string `json:"created_at"`
					Text      string `json:"text"`
				} `json:"node"`
			} `json:"edges"`
		} `json:"edge_media_to_caption"`
		TakenAtTimestamp      int              `json:"taken_at_timestamp"`
		EdgeMediaToComment    CommonCountField `json:"edge_media_to_comment"`
		EdgeMediaPreviewLike  CommonCountField `json:"edge_media_preview_like"`
		Owner                 Owner            `json:"owner"`
		EdgeSidecarToChildren *struct {
			Edges []struct {
				Node struct {
					Typename         string              `json:"__typename"`
					ID               string              `json:"id"`
					Shortcode        string              `json:"shortcode"`
					Dimensions       *Dimensions         `json:"dimensions"`
					DisplayResources *[]DisplayResources `json:"display_resources"`
					IsVideo          bool                `json:"is_video"`
					VideoUrl         string              `json:"video_url"`
				} `json:"node"`
			} `json:"edges"`
		} `json:"edge_sidecar_to_children"`
		//	Reels Only
		VideoPlayCount *int   `json:"video_play_count"`
		VideoViewCount *int   `json:"video_view_count"`
		VideoUrl       string `json:"video_url"`
	} `json:"shortcode_media"`
}

type Dimensions struct {
	Height int `json:"height"`
	Width  int `json:"width"`
}

type CommonCountField struct {
	Count int `json:"count"`
}

type DisplayResources struct {
	Src          string `json:"src"`
	ConfigWidth  int    `json:"config_width"`
	ConfigHeight int    `json:"config_height"`
}

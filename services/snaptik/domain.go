package snaptik

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
)

type ToReadableMessageOpts struct {
	Author           discord.User
	AttachmentUrl    *string
	File             *discord.File
	MessageReference snowflake.ID
	Data             *TiktokResult
}

type FacebookResult struct {
	Error bool `json:"error"`
	Data  struct {
		ID        *string           `json:"id"`
		Link      *string           `json:"link"`
		Title     string            `json:"title"`
		Des       string            `json:"des"`
		Thumbnail string            `json:"thumbnail"`
		SD        *string           `json:"sd,omitempty"`
		HD        *string           `json:"hd,omitempty"`
		Mute      map[string]string `json:"mute"`
		Music     string            `json:"music"`
		Fi        string            `json:"fi"`
		AudioURL  string            `json:"audio_url"`
	} `json:"data"`
}

type TiktokResult struct {
	Status            string        `json:"status"`
	AwemeID           string        `json:"aweme_id"`
	Thumbnail         string        `json:"thumbnail"`
	Name              string        `json:"name"`
	AuthID            string        `json:"auth_id"`
	URL               string        `json:"url"`
	Des               string        `json:"des"`
	PlayCount         interface{}   `json:"play_count"`
	VideoID           string        `json:"video_id"`
	AuthAvatar        string        `json:"auth_avatar"`
	VideoLink         string        `json:"video_link"`
	Music             string        `json:"music"`
	DL                string        `json:"dl"`
	Snapxcdn          string        `json:"snapxcdn"`
	OriginalVideoLink string        `json:"original_video_link"`
	Render            *TiktokRender `json:"render,omitempty"`
}

type TiktokRender struct {
	Img  []string `json:"img"`
	Link string   `json:"link"`
}

type InstagramPostType string

const (
	GraphSidecar InstagramPostType = "GraphSidecar"
	GraphImage   InstagramPostType = "GraphImage"
	GraphVideo   InstagramPostType = "GraphVideo"
)

type InstagramResult struct {
	StatusCode int  `json:"status_code"`
	Data       Data `json:"data"`
}

type Data struct {
	Type          InstagramPostType `json:"__type"`
	ID            string            `json:"id"`
	Shortcode     string            `json:"shortcode"`
	DisplayURL    *string           `json:"display_url"`
	Owner         Owner             `json:"owner"`
	Stats         Stats             `json:"stats"`
	Title         string            `json:"title"`
	Items         []Item            `json:"items,omitempty"`
	VideoURL      *string           `json:"video_url,omitempty"`
	VideoDuration *int              `json:"video_duration,omitempty"`
}

type Owner struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url"`
}

type Stats struct {
	ViewCount    *int `json:"view_count,omitempty"`
	PlayCount    *int `json:"play_count,omitempty"`
	LikeCount    *int `json:"like_count,omitempty"`
	CommentCount *int `json:"comment_count,omitempty"`
}

type Item struct {
	Type          InstagramPostType `json:"__type"`
	URL           *string           `json:"url,omitempty"`
	Width         *int              `json:"width,omitempty"`
	Height        *int              `json:"height,omitempty"`
	ID            string            `json:"id,omitempty"`
	Shortcode     string            `json:"shortcode,omitempty"`
	DisplayURL    *string           `json:"display_url,omitempty"`
	Owner         Owner             `json:"owner,omitempty"`
	Stats         Stats             `json:"stats,omitempty"`
	Title         string            `json:"title,omitempty"`
	VideoURL      *string           `json:"video_url,omitempty"`
	VideoDuration *int              `json:"video_duration,omitempty"`
}

type Snaptik struct {
	Token   string
	BaseURL string
}

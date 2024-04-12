package tiktok

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
)

type ToReadableMessageOpts struct {
	Author           discord.User
	AttachmentUrl    *string
	File             *discord.File
	MessageReference snowflake.ID
	Data             *ParsedData
}

type ParsedData struct {
	Id         string           `json:"id"`
	Url        string           `json:"url"`
	Caption    string           `json:"caption"`
	CreateTime int64            `json:"create_time"`
	Author     AuthorData       `json:"author"`
	Music      MusicData        `json:"music"`
	Statistics StatisticsData   `json:"statistics"`
	CoverData  *ParsedCoverData `json:"cover_data,omitempty"`
	Hashtags   []HashtagData    `json:"hashtags"`
	UrlType    string           `json:"url_type"`
	VideoData  *ParsedVideoData `json:"video_data,omitempty"`
	ImageData  *ParsedImageData `json:"image_data,omitempty"`
}

type ParsedCoverData struct {
	Cover        CoverData `json:"cover"`
	OriginCover  CoverData `json:"origin_cover"`
	DynamicCover CoverData `json:"dynamic_cover"`
}

type ParsedVideoData struct {
	WmVideoURL   string `json:"wm_video_url"`
	HDWmVideoURL string `json:"hd_wm_video_url"`
	HDVideoURL   string `json:"hd_video_url"`
	VideoURL     string `json:"video_url"`
}

type ParsedImageData struct {
	WMImages []string `json:"wm_images"`
	Images   []string `json:"images"`
}

type AuthorData struct {
	Uid         string `json:"uid"`
	Nickname    string `json:"nickname"`
	Signature   string `json:"signature"`
	AvatarThumb struct {
		Uri     string   `json:"uri"`
		UrlList []string `json:"url_list"`
		Width   int      `json:"width"`
		Height  int      `json:"height"`
	} `json:"avatar_thumb"`
	AvatarMedium struct {
		Uri     string   `json:"uri"`
		UrlList []string `json:"url_list"`
		Width   int      `json:"width"`
		Height  int      `json:"height"`
	} `json:"avatar_medium"`
	UniqueId         string `json:"unique_id"`
	VerificationType int    `json:"verification_type"`
	CoverUrl         []struct {
		Uri     string   `json:"uri"`
		UrlList []string `json:"url_list"`
		Width   int      `json:"width"`
		Height  int      `json:"height"`
	} `json:"cover_url"`
	Avatar168X168 struct {
		Uri     string   `json:"uri"`
		UrlList []string `json:"url_list"`
		Width   int      `json:"width"`
		Height  int      `json:"height"`
	} `json:"avatar_168x168"`
	Avatar300X300 struct {
		Uri     string   `json:"uri"`
		UrlList []string `json:"url_list"`
		Width   int      `json:"width"`
		Height  int      `json:"height"`
	} `json:"avatar_300x300"`
}

type MusicData struct {
	Id      int64  `json:"id"`
	IdStr   string `json:"id_str"`
	Title   string `json:"title"`
	Author  string `json:"author"`
	Album   string `json:"album"`
	CoverHd struct {
		Uri     string   `json:"uri"`
		UrlList []string `json:"url_list"`
		Width   int      `json:"width"`
		Height  int      `json:"height"`
	} `json:"cover_hd"`
	CoverLarge struct {
		Uri     string   `json:"uri"`
		UrlList []string `json:"url_list"`
		Width   int      `json:"width"`
		Height  int      `json:"height"`
	} `json:"cover_large"`
	CoverMedium struct {
		Uri     string   `json:"uri"`
		UrlList []string `json:"url_list"`
		Width   int      `json:"width"`
		Height  int      `json:"height"`
	} `json:"cover_medium"`
	CoverThumb struct {
		Uri     string   `json:"uri"`
		UrlList []string `json:"url_list"`
		Width   int      `json:"width"`
		Height  int      `json:"height"`
	} `json:"cover_thumb"`
	PlayUrl struct {
		Uri     string   `json:"uri"`
		UrlList []string `json:"url_list"`
		Width   int      `json:"width"`
		Height  int      `json:"height"`
	} `json:"play_url"`
}

type VideoData struct {
	PlayAddr struct {
		Uri      string   `json:"uri"`
		UrlList  []string `json:"url_list"`
		Width    int      `json:"width"`
		Height   int      `json:"height"`
		UrlKey   string   `json:"url_key"`
		DataSize int      `json:"data_size"`
		FileHash string   `json:"file_hash"`
	} `json:"play_addr"`
	Cover        CoverData `json:"cover"`
	Height       int       `json:"height"`
	Width        int       `json:"width"`
	DynamicCover CoverData `json:"dynamic_cover"`
	OriginCover  CoverData `json:"origin_cover"`
	Ratio        string    `json:"ratio"`
	DownloadAddr struct {
		Uri      string   `json:"uri"`
		UrlList  []string `json:"url_list"`
		Width    int      `json:"width"`
		Height   int      `json:"height"`
		DataSize int      `json:"data_size"`
	} `json:"download_addr"`
	HasWatermark bool `json:"has_watermark"`
	BitRate      []struct {
		GearName    string `json:"gear_name"`
		QualityType int    `json:"quality_type"`
		BitRate     int    `json:"bit_rate"`
		PlayAddr    struct {
			Uri      string   `json:"uri"`
			UrlList  []string `json:"url_list"`
			Width    int      `json:"width"`
			Height   int      `json:"height"`
			UrlKey   string   `json:"url_key"`
			DataSize int      `json:"data_size"`
			FileHash string   `json:"file_hash"`
		} `json:"play_addr"`
		IsH265    int         `json:"is_h265"`
		IsBytevc1 int         `json:"is_bytevc1"`
		DubInfos  interface{} `json:"dub_infos"`
		HDRType   string      `json:"HDR_type"`
		HDRBit    string      `json:"HDR_bit"`
	} `json:"bit_rate"`
	Duration               int `json:"duration"`
	DownloadSuffixLogoAddr struct {
		Uri      string   `json:"uri"`
		UrlList  []string `json:"url_list"`
		Width    int      `json:"width"`
		Height   int      `json:"height"`
		DataSize int      `json:"data_size"`
	} `json:"download_suffix_logo_addr"`
	HasDownloadSuffixLogoAddr bool        `json:"has_download_suffix_logo_addr"`
	IsH265                    int         `json:"is_h265"`
	CdnUrlExpired             int         `json:"cdn_url_expired"`
	NeedSetToken              bool        `json:"need_set_token"`
	MiscDownloadAddrs         string      `json:"misc_download_addrs"`
	Tags                      interface{} `json:"tags"`
	BigThumbs                 interface{} `json:"big_thumbs"`
	IsBytevc1                 int         `json:"is_bytevc1"`
	Meta                      string      `json:"meta"`
	SourceHDRType             int         `json:"source_HDR_type"`
}

type StatisticsData struct {
	AwemeId            string `json:"aweme_id"`
	CommentCount       int    `json:"comment_count"`
	DiggCount          int    `json:"digg_count"`
	DownloadCount      int    `json:"download_count"`
	PlayCount          int    `json:"play_count"`
	ShareCount         int    `json:"share_count"`
	ForwardCount       int    `json:"forward_count"`
	LoseCount          int    `json:"lose_count"`
	LoseCommentCount   int    `json:"lose_comment_count"`
	WhatsappShareCount int    `json:"whatsapp_share_count"`
	CollectCount       int    `json:"collect_count"`
}

type CoverData struct {
	Uri     string   `json:"uri"`
	UrlList []string `json:"url_list"`
	Width   int      `json:"width"`
	Height  int      `json:"height"`
}

type HashtagData struct {
	Start       int    `json:"start"`
	End         int    `json:"end"`
	UserId      string `json:"user_id"`
	Type        int    `json:"type"`
	HashtagName string `json:"hashtag_name"`
	HashtagId   string `json:"hashtag_id"`
	IsCommerce  bool   `json:"is_commerce"`
	SecUid      string `json:"sec_uid"`
}

type RawAweme struct {
	AwemeType     int            `json:"aweme_type"`
	AwemeId       string         `json:"aweme_id"`
	Desc          string         `json:"desc"`
	CreateTime    int            `json:"create_time"`
	Author        AuthorData     `json:"author"`
	Music         MusicData      `json:"music"`
	Video         VideoData      `json:"video"`
	Statistics    StatisticsData `json:"statistics"`
	TextExtra     []HashtagData  `json:"text_extra"`
	ImagePostInfo *ImagePostInfo `json:"image_post_info"`
}

type ImagePostInfo struct {
	Images []struct {
		DisplayImage struct {
			Uri     string   `json:"uri"`
			UrlList []string `json:"url_list"`
			Width   int      `json:"width"`
			Height  int      `json:"height"`
		} `json:"display_image"`
		OwnerWatermarkImage struct {
			Uri     string   `json:"uri"`
			UrlList []string `json:"url_list"`
			Width   int      `json:"width"`
			Height  int      `json:"height"`
		} `json:"owner_watermark_image"`
		UserWatermarkImage struct {
			Uri     string   `json:"uri"`
			UrlList []string `json:"url_list"`
			Width   int      `json:"width"`
			Height  int      `json:"height"`
		} `json:"user_watermark_image"`
		Thumbnail struct {
			Uri     string   `json:"uri"`
			UrlList []string `json:"url_list"`
			Width   int      `json:"width"`
			Height  int      `json:"height"`
		} `json:"thumbnail"`
		BitrateImages interface{} `json:"bitrate_images"`
	} `json:"images"`
	ImagePostCover struct {
		DisplayImage struct {
			Uri     string   `json:"uri"`
			UrlList []string `json:"url_list"`
			Width   int      `json:"width"`
			Height  int      `json:"height"`
		} `json:"display_image"`
		OwnerWatermarkImage struct {
			Uri     string   `json:"uri"`
			UrlList []string `json:"url_list"`
			Width   int      `json:"width"`
			Height  int      `json:"height"`
		} `json:"owner_watermark_image"`
		UserWatermarkImage struct {
			Uri     string   `json:"uri"`
			UrlList []string `json:"url_list"`
			Width   int      `json:"width"`
			Height  int      `json:"height"`
		} `json:"user_watermark_image"`
		Thumbnail struct {
			Uri     string   `json:"uri"`
			UrlList []string `json:"url_list"`
			Width   int      `json:"width"`
			Height  int      `json:"height"`
		} `json:"thumbnail"`
		BitrateImages interface{} `json:"bitrate_images"`
	} `json:"image_post_cover"`
}

type APIResponse struct {
	AwemeList []RawAweme `json:"aweme_list"`
}

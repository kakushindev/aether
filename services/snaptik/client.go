package snaptik

import (
	"fmt"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/go-resty/resty/v2"
	"github.com/golang-jwt/jwt/v5"
	. "github.com/icza/gox/gox"
	"github.com/kakushindev/aether/response"
	"github.com/kakushindev/aether/services/instagram"
	"github.com/kakushindev/aether/utils"
	"go.openly.dev/pointy"
	"log"
	"log/slog"
	"time"
)

const BASE_URL = "https://api.snapx.info/v1"

type Client interface {
	FetchFacebook(url string) (*FacebookResult, error)
	FetchTiktok(url string) (*TiktokResult, error)
	FetchInstagram(url string) (*InstagramResult, error)
	ParseRawInstagramPost(raw InstagramResult) *instagram.ParsedData
	// ToReadableMessage formats the media content to readable message
	ToReadableMessage(opts ToReadableMessageOpts) *discord.MessageCreateBuilder
}

type snaptikClient struct {
	client *resty.Client
	token  *string
}

func (s *snaptikClient) ToReadableMessage(opts ToReadableMessageOpts) *discord.MessageCreateBuilder {
	data := opts.Data
	var caption string = data.Des
	var videoURL string = data.VideoLink
	var author string = data.Name

	var baseMessage = discord.NewMessageCreateBuilder().
		SetMessageReferenceByID(opts.MessageReference).
		SetAllowedMentions(&discord.AllowedMentions{RepliedUser: true, Users: []snowflake.ID{opts.Author.ID}})

	caption = utils.EscapeMarkdown(caption, utils.EscapeMarkdownOptions{
		Bold:              true,
		BulletedList:      true,
		CodeBlock:         true,
		CodeBlockContent:  false,
		Escape:            true,
		Heading:           true,
		InlineCode:        true,
		InlineCodeContent: false,
		Italic:            true,
		MaskedLink:        true,
		NumberedList:      true,
		Spoiler:           true,
		Strikethrough:     true,
		Underline:         true,
	})

	if opts.AttachmentUrl == nil && opts.File != nil {
		return baseMessage.
			SetFiles(opts.File).
			SetContentf("**Requested by %s**", opts.Author.Mention()).
			AddEmbeds(
				response.CreateEmbed(response.ColorDiscordDark, nil, nil).
					SetTitlef("**%s**", author).
					SetURL(videoURL).
					SetDescription(caption).
					Build())
	}

	return baseMessage.
		SetContentf("**Requested by %s**\n"+
			"### **%s**\n"+
			"> %s\n"+
			"%s",
			opts.Author.Mention(),
			author,
			caption,
			videoURL,
		)
}

func NewSnaptik(restyClient *resty.Client) Client {
	client := &snaptikClient{client: restyClient}
	client.token = pointy.String(client.generateJWT(10))
	return client
}

func (s *snaptikClient) FetchFacebook(url string) (*FacebookResult, error) {
	facebookResponse, err := s.baseRequest().SetResult(&FacebookResult{}).Get(fmt.Sprintf("%s/fb?url=%s", BASE_URL, url))
	if err != nil {
		return nil, err
	}

	var result = facebookResponse.Result().(*FacebookResult)
	return result, nil
}

func (s *snaptikClient) FetchTiktok(url string) (*TiktokResult, error) {
	tiktokResponse, err := s.baseRequest().SetResult(&TiktokResult{}).Get(fmt.Sprintf("%s/tiktok?url=%s", BASE_URL, url))
	if err != nil {
		return nil, err
	}

	var result = tiktokResponse.Result().(*TiktokResult)
	return result, nil
}

func (s *snaptikClient) FetchInstagram(url string) (*InstagramResult, error) {
	instagramResponse, err := s.baseRequest().SetResult(&InstagramResult{}).Get(fmt.Sprintf("%s/instagram?url=%s", BASE_URL, url))
	if err != nil {
		return nil, err
	}

	var result = instagramResponse.Result().(*InstagramResult)
	return result, nil
}

func (s *snaptikClient) ParseRawInstagramPost(raw InstagramResult) *instagram.ParsedData {
	mediaData := raw.Data
	isReels := mediaData.Type == GraphVideo
	url := fmt.Sprintf("https://www.instagram.com/%s/%s", IfString(isReels, "reel", "p"), mediaData.Shortcode)
	var media []instagram.Media

	switch mediaData.Type {
	case GraphImage:
		media = append(media, instagram.Media{
			IsVideo: false,
			Url:     *mediaData.Items[len(mediaData.Items)-1].URL,
		})
		break

	case GraphVideo:
		media = append(media, instagram.Media{
			IsVideo: true,
			Url:     *mediaData.VideoURL,
		})
		break

	case GraphSidecar:
		for _, edge := range mediaData.Items {

			switch edge.Type {
			case GraphImage:
				media = append(media, instagram.Media{
					IsVideo: false,
					Url:     *edge.DisplayURL,
				})
				break
			case GraphVideo:
				media = append(media, instagram.Media{
					IsVideo: true,
					Url:     *edge.VideoURL,
				})
				break
			default:
				slog.Warn("unsupported instagram sidecar children", slog.Any("__type", edge.Type))
			}
		}
		break

	default:
		slog.Warn("unsupported instagram media", slog.Any("__type", mediaData.Type))
	}

	playCount := 0
	viewCount := 0

	if mediaData.Type == GraphVideo {
		playCount = *mediaData.Stats.PlayCount
		viewCount = *mediaData.Stats.ViewCount
	}

	return &instagram.ParsedData{
		Id:           mediaData.Shortcode,
		Url:          url,
		Caption:      mediaData.Title,
		Media:        media,
		PlayCount:    pointy.Int(playCount),
		ViewCount:    pointy.Int(viewCount),
		CommentCount: *mediaData.Stats.CommentCount,
		LikeCount:    *mediaData.Stats.LikeCount,
		Owner: instagram.Owner{
			ID:            mediaData.Owner.ID,
			ProfilePicURL: mediaData.Owner.AvatarURL,
			Username:      mediaData.Owner.Username,
			FullName:      "",
		},
	}
}
func (s *snaptikClient) baseRequest() *resty.Request {
	expiryStatus := s.checkTokenExpiry(*s.token)
	if expiryStatus {
		s.token = pointy.String(s.generateJWT(10))
	}
	return s.client.R().SetHeaders(map[string]string{
		"Host":            "api.snapx.info",
		"Content-Type":    "application/json; charset=utf-8",
		"x-app-id":        "22062234009186",
		"x-app-token":     *s.token,
		"Accept-Encoding": "gzip",
		"User-Agent":      "okhttp/4.9.3",
	})
}

func (s *snaptikClient) checkTokenExpiry(token string) bool {
	if token == "" {
		log.Fatal("token is undefined!")
	}
	parsedToken, _, err := jwt.NewParser().ParseUnverified(token, jwt.MapClaims{})
	if err != nil {
		log.Fatal(err)
	}
	claims := parsedToken.Claims.(jwt.MapClaims)
	exp := int64(claims["exp"].(float64))
	return time.Now().Unix() >= exp
}

func (s *snaptikClient) generateJWT(expireTimeMinutes int) string {
	if s.token != nil && !s.checkTokenExpiry(*s.token) {
		fmt.Println("Token has not expired")
		return *s.token
	}

	secretKey := []byte("pkHlLyo2tCVDSA")
	claims := jwt.MapClaims{
		"exp": time.Now().Add(time.Duration(expireTimeMinutes) * time.Minute).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(secretKey)
	if err != nil {
		log.Fatal(err)
	}
	return tokenString
}

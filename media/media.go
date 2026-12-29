// Package media holds the platform independent description of a post and its files.
package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"

	"github.com/kakushindev/aether/links"
)

const UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"

// ErrTooLarge is returned when a file exceeds the size it may be uploaded with.
var ErrTooLarge = errors.New("file is too large")

type Post struct {
	Link      links.Link
	Author    string
	AuthorURL string
	Caption   string
	Likes     int64
	Comments  int64
	Views     int64
	Items     []Item
	// Audio is the soundtrack of a slideshow.
	Audio Fetch
}

type Item struct {
	Fetch Fetch
}

// Fetch stores a file at base plus a fitting extension and returns the resulting path.
type Fetch func(ctx context.Context, base string, limit int64) (string, error)

var extensions = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/heic": ".heic",
	"video/mp4":  ".mp4",
	"audio/mpeg": ".mp3",
	"audio/mp4":  ".m4a",
}

// FromURL fetches a file that is served without cookies.
func FromURL(client *http.Client, url string) Fetch {
	return func(ctx context.Context, base string, limit int64) (string, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", UserAgent)

		res, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer res.Body.Close()

		if res.StatusCode != http.StatusOK {
			return "", fmt.Errorf("media host answered %s", res.Status)
		}
		if res.ContentLength > limit {
			return "", ErrTooLarge
		}
		contentType, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
		ext, ok := extensions[contentType]
		if !ok {
			return "", fmt.Errorf("media host sent unexpected content type %q", contentType)
		}

		file, err := os.Create(base + ext)
		if err != nil {
			return "", err
		}
		n, err := io.Copy(file, io.LimitReader(res.Body, limit+1))
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return "", err
		}
		if n > limit {
			return "", ErrTooLarge
		}
		return file.Name(), nil
	}
}

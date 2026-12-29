// Package twitter looks up tweets through the FxTwitter API.
package twitter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Client struct {
	http *http.Client
}

func New(httpClient *http.Client) *Client {
	return &Client{http: httpClient}
}

// Handle returns the username of the tweet's author, for links that don't carry it.
func (c *Client) Handle(ctx context.Context, tweetID string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.fxtwitter.com/i/status/"+tweetID, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "aether (+https://github.com/kakushindev/aether)")
	res, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fxtwitter answered %s", res.Status)
	}

	var body struct {
		Tweet struct {
			Author struct {
				ScreenName string `json:"screen_name"`
			} `json:"author"`
		} `json:"tweet"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return "", err
	}
	return body.Tweet.Author.ScreenName, nil
}

// Package xkcd downloads a random xkcd comic. The comics are licensed under CC BY-NC 2.5,
// so every post made from a comic links back to xkcd.com.
package xkcd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/storm-legacy/kiwuis-labs/internal/post"
)

// latestURL describes the newest comic, and its number is the upper bound for the random pick.
const latestURL = "https://xkcd.com/info.0.json"

// client has a short timeout, so a network without internet access fails fast.
var client = http.Client{Timeout: 3 * time.Second}

// Comic is a downloaded comic with its image, ready to be saved as a post.
type Comic struct {
	Num       int
	Title     string
	Alt       string
	Link      string
	Image     []byte
	ImageType string
}

type info struct {
	Num       int    `json:"num"`
	SafeTitle string `json:"safe_title"`
	Alt       string `json:"alt"`
	Img       string `json:"img"`
}

// Text is the post text: title, alt text and the attribution the licence requires.
func (c Comic) Text() string {
	return fmt.Sprintf("xkcd #%d: %s\n%s\nŹródło: %s (CC BY-NC 2.5)", c.Num, c.Title, c.Alt, c.Link)
}

// Random picks a comic whose image fits the post limits; a few comics are larger than 1 MB.
func Random(ctx context.Context) (Comic, error) {
	var latest info
	if err := getJSON(ctx, latestURL, &latest); err != nil {
		return Comic{}, err
	}
	var err error
	for range 3 {
		var c Comic
		if c, err = fetch(ctx, pick(latest.Num)); err == nil {
			return c, nil
		}
	}
	return Comic{}, err
}

func fetch(ctx context.Context, num int) (Comic, error) {
	var i info
	if err := getJSON(ctx, fmt.Sprintf("https://xkcd.com/%d/info.0.json", num), &i); err != nil {
		return Comic{}, err
	}
	image, err := get(ctx, i.Img)
	if err != nil {
		return Comic{}, err
	}
	contentType, err := post.CheckImage(image)
	if err != nil {
		return Comic{}, fmt.Errorf("xkcd #%d: %w", num, err)
	}
	return Comic{
		Num:       i.Num,
		Title:     i.SafeTitle,
		Alt:       i.Alt,
		Link:      fmt.Sprintf("https://xkcd.com/%d/", i.Num),
		Image:     image,
		ImageType: contentType,
	}, nil
}

// pick skips comic 404, which xkcd leaves out as a joke and answers with 404 Not Found.
func pick(latest int) int {
	for {
		if n := rand.IntN(latest) + 1; n != 404 {
			return n
		}
	}
}

func getJSON(ctx context.Context, rawURL string, v any) error {
	body, err := get(ctx, rawURL)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

func get(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s odpowiedział %s", rawURL, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, post.MaxImage+1))
}

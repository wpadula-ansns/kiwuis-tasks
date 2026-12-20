// Package sala connects the app to the classroom server, whose address the teacher writes on the board.
// The server runs only during the classes, so every call has a short timeout,
// and after a failure the app does not ask again for 15 seconds.
package sala

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/storm-legacy/kiwuis-labs/internal/hub"
	"github.com/storm-legacy/kiwuis-labs/internal/store"
)

var client = http.Client{Timeout: 2 * time.Second}

type Client struct {
	base     string
	mu       sync.Mutex
	failedAt time.Time
}

// New returns nil when the address is empty; the app then shows only local entries.
func New(addr string) *Client {
	addr = strings.TrimRight(strings.TrimSpace(addr), "/")
	if addr == "" {
		return nil
	}
	if !strings.Contains(addr, "://") {
		addr = "http://" + addr
	}
	return &Client{base: addr}
}

func (c *Client) Addr() string { return c.base }

// ImageURL is loaded by the browser straight from the classroom server.
func (c *Client) ImageURL(uid string) string { return c.base + "/zdjecie/" + url.PathEscape(uid) }

// Down reports a recent failure, so the page does not wait for a server that is off.
func (c *Client) Down() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Since(c.failedAt) < 15*time.Second
}

func (c *Client) result(err error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		if time.Since(c.failedAt) >= 15*time.Second {
			slog.Warn("serwer w sali nie odpowiada", "addr", c.base, "err", err)
		}
		c.failedAt = time.Now()
	} else {
		c.failedAt = time.Time{}
	}
	return err
}

// SendPost sends a post with its image as a multipart form.
func (c *Client) SendPost(ctx context.Context, p store.Post) error {
	if c.Down() {
		return fmt.Errorf("serwer w sali nie odpowiada")
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for k, v := range map[string]string{"uid": p.UID, "nick": p.Nick, "body": p.Body, "pod": p.Pod, "version": p.Version} {
		form.WriteField(k, v)
	}
	if len(p.Image) > 0 {
		part, _ := form.CreateFormFile("image", "zdjecie")
		part.Write(p.Image)
	}
	form.Close()
	return c.send(ctx, "/api/posty", form.FormDataContentType(), &body)
}

// SendMessage sends a chat message as a URL-encoded form.
func (c *Client) SendMessage(ctx context.Context, m store.Message) error {
	if c.Down() {
		return fmt.Errorf("serwer w sali nie odpowiada")
	}
	values := url.Values{"uid": {m.UID}, "nick": {m.Nick}, "body": {m.Body}, "pod": {m.Pod}, "version": {m.Version}}
	return c.send(ctx, "/api/czat", "application/x-www-form-urlencoded", strings.NewReader(values.Encode()))
}

// Posts returns the newest posts from the classroom.
func (c *Client) Posts(ctx context.Context) ([]hub.Post, error) {
	var posts []hub.Post
	return posts, c.get(ctx, "/api/posty", &posts)
}

// Messages returns the newest chat messages from the classroom.
func (c *Client) Messages(ctx context.Context) ([]hub.Message, error) {
	var messages []hub.Message
	return messages, c.get(ctx, "/api/czat", &messages)
}

func (c *Client) get(ctx context.Context, path string, v any) error {
	if c.Down() {
		return fmt.Errorf("serwer w sali nie odpowiada")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return c.result(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return c.result(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return c.result(fmt.Errorf("%s odpowiedział %s", c.base+path, resp.Status))
	}
	return c.result(json.NewDecoder(resp.Body).Decode(v))
}

// send treats a refused entry (e.g. the rate limit) as an answer, not as a server failure.
func (c *Client) send(ctx context.Context, path, contentType string, body io.Reader) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, body)
	if err != nil {
		return c.result(err)
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := client.Do(req)
	if err != nil {
		return c.result(err)
	}
	defer resp.Body.Close()
	c.result(nil)
	if resp.StatusCode != http.StatusCreated {
		var answer struct {
			Error string `json:"error"`
		}
		json.NewDecoder(resp.Body).Decode(&answer)
		return fmt.Errorf("serwer w sali odrzucił wpis: %s", answer.Error)
	}
	return nil
}

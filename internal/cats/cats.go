// Package cats downloads random cat images from cataas.com into the pobrane directory.
package cats

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const catURL = "https://cataas.com/cat?width=300"

// client has a short timeout, so a network without internet access fails fast.
var client = http.Client{Timeout: 3 * time.Second}

// Dir is relative to the working directory, /app in the image.
const Dir = "pobrane"

type Result struct {
	File  string
	Error string
}

// Fetch saves a random cat image from cataas.com, so the files show what the container received.
func Fetch() Result {
	body, contentType, err := download(catURL)
	if err != nil {
		slog.Error("błąd pobierania z API", "url", catURL, "err", err)
		return Result{Error: err.Error()}
	}

	name := "kot-" + time.Now().Format("2006-01-02_15-04-05") + extension(contentType)
	if err := save(name, body); err != nil {
		slog.Error("błąd zapisu pliku", "file", name, "err", err)
		return Result{Error: err.Error()}
	}
	return Result{File: name}
}

func download(rawURL string) ([]byte, string, error) {
	resp, err := client.Get(rawURL)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%s odpowiedział %s", rawURL, resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	return body, resp.Header.Get("Content-Type"), err
}

// extension follows the Content-Type, because cataas.com also serves PNG and GIF images.
func extension(contentType string) string {
	switch contentType {
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	default:
		return ".jpg"
	}
}

func save(name string, data []byte) error {
	if err := os.MkdirAll(Dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(Dir, name), data, 0o644)
}

// Files lists the newest file first, because the names start with the date.
func Files() []string {
	entries, err := os.ReadDir(Dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	slices.Reverse(names)
	return names
}

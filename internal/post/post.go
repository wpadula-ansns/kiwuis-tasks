// Package post checks the nick, text and image of a post, the same way in the app and on the classroom server.
package post

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxNick  = 32
	MaxBody  = 500
	MaxChat  = 300
	MaxImage = 1 << 20 // 1 MB
)

var (
	ErrNick       = errors.New("nick musi mieć od 1 do 32 znaków")
	ErrBody       = errors.New("post musi mieć treść do 500 znaków lub zdjęcie")
	ErrChat       = errors.New("wiadomość musi mieć od 1 do 300 znaków")
	ErrImageSize  = errors.New("zdjęcie jest większe niż 1 MB")
	ErrImageType  = errors.New("zdjęcie musi być w formacie JPEG, PNG lub GIF")
	allowedImages = []string{"image/jpeg", "image/png", "image/gif"}
)

// Nick trims the nick and rejects control characters, which would break the page layout.
func Nick(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > MaxNick || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return "", ErrNick
	}
	return s, nil
}

// Body trims the text; an empty text is allowed only together with an image.
func Body(s string, hasImage bool) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > MaxBody || (s == "" && !hasImage) {
		return "", ErrBody
	}
	return s, nil
}

// Chat trims a chat message.
func Chat(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > MaxChat {
		return "", ErrChat
	}
	return s, nil
}

// ReadImage reads one byte more than MaxImage, so CheckImage can tell that the image is too large.
func ReadImage(r io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, MaxImage+1))
}

// CheckImage returns the content type of an image no larger than MaxImage,
// detected from the data and not from the file name.
func CheckImage(data []byte) (string, error) {
	if len(data) > MaxImage {
		return "", ErrImageSize
	}
	contentType := http.DetectContentType(data)
	for _, allowed := range allowedImages {
		if contentType == allowed {
			return contentType, nil
		}
	}
	return "", ErrImageType
}

// NewUID identifies a post across the app and the classroom server, so a post is never shown twice.
func NewUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

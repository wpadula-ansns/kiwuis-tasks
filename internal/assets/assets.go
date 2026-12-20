// Package assets embeds the stylesheets, so the page works without internet access in the classroom.
package assets

import (
	"embed"
	"net/http"
)

// bulma.min.css is Bulma 1.0.4 (MIT License, https://bulma.io).
//
//go:embed bulma.min.css app.css
var files embed.FS

// Handler serves the stylesheets under /static/.
func Handler() http.Handler {
	return http.StripPrefix("/static/", http.FileServerFS(files))
}

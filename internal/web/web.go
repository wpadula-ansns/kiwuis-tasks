// Package web serves the lab page and handles its two buttons.
package web

import (
	"embed"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/storm-legacy/kiwuis-labs/internal/cache"
	"github.com/storm-legacy/kiwuis-labs/internal/cats"
	"github.com/storm-legacy/kiwuis-labs/internal/config"
	"github.com/storm-legacy/kiwuis-labs/internal/database"
)

//go:embed templates static
var content embed.FS

var page = template.Must(template.ParseFS(content, "templates/index.html"))

type server struct {
	db    *database.DB
	cache *cache.Cache
}

type pageData struct {
	Album    string
	Date     string
	Hostname string
	System   string
	Port     string
	Files    []string
	Fetch    *cats.Result
	Query    *database.Result
	DBSet    bool
	DB       *database.ServerInfo
}

// Serve connects to the database and the cache when they are configured, then listens on PORT.
func Serve() error {
	static, err := fs.Sub(content, "static")
	if err != nil {
		return err
	}
	s := server{db: database.Open(), cache: cache.Open()}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.Handle("GET /pobrane/", http.StripPrefix("/pobrane/", http.FileServer(http.Dir(cats.Dir))))
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("POST /pobierz", s.fetch)
	mux.HandleFunc("POST /zapytanie", s.query)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok\n"))
	})

	slog.Info("serwer nasłuchuje", "port", config.Port())
	return http.ListenAndServe(":"+config.Port(), logRequests(mux))
}

func (s server) index(w http.ResponseWriter, _ *http.Request) {
	s.render(w, pageData{})
}

func (s server) fetch(w http.ResponseWriter, _ *http.Request) {
	result := cats.Fetch()
	s.render(w, pageData{Fetch: &result})
}

func (s server) query(w http.ResponseWriter, r *http.Request) {
	result := s.cache.Query(r.Context(), s.db, r.FormValue("album"))
	s.render(w, pageData{Query: &result})
}

// render fills in the fields shared by every view, so handlers set only their own result.
func (s server) render(w http.ResponseWriter, data pageData) {
	data.Album = config.Album()
	data.Date = config.Date()
	data.Hostname, _ = os.Hostname()
	data.System = OSRelease()
	data.Port = config.Port()
	data.Files = cats.Files()
	data.DBSet = s.db != nil
	data.DB = s.db.Info()
	if err := page.Execute(w, data); err != nil {
		slog.Error("błąd generowania strony", "err", err)
	}
}

// OSRelease returns PRETTY_NAME from /etc/os-release, the file every current distribution ships.
func OSRelease() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "nieznany"
	}
	for _, line := range strings.Split(string(data), "\n") {
		if value, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			return strings.Trim(value, `"`)
		}
	}
	return "nieznany"
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("żądanie HTTP", "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "duration", time.Since(start).Round(time.Microsecond))
	})
}

// statusRecorder remembers the status code, so the request log shows it.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

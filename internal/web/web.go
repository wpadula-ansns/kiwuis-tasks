// Package web serves Studentownia: a single list of posts with text and images, written under a nick,
// and a chat.
package web

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // the ubuntu base image has no time zone files

	"github.com/storm-legacy/kiwuis-labs/internal/assets"
	"github.com/storm-legacy/kiwuis-labs/internal/config"
	"github.com/storm-legacy/kiwuis-labs/internal/post"
	"github.com/storm-legacy/kiwuis-labs/internal/store"
	"github.com/storm-legacy/kiwuis-labs/internal/version"
	"github.com/storm-legacy/kiwuis-labs/internal/xkcd"
)

//go:embed templates
var templates embed.FS

var page = template.Must(template.ParseFS(templates, "templates/index.html"))

var warsaw, _ = time.LoadLocation("Europe/Warsaw")

// messages maps a code from the redirect URL to the text on the page,
// so the URL never carries free text into the page.
var messages = map[string]string{
	"baza":       "Nie udało się zapisać: brak połączenia z bazą danych.",
	"nick":       "Nick musi mieć od 1 do 32 znaków.",
	"brak-nicku": "Najpierw podaj nick.",
	"tresc":      "Post musi mieć treść do 500 znaków lub zdjęcie.",
	"rozmiar":    "Zdjęcie jest większe niż 1 MB.",
	"typ":        "Zdjęcie musi być w formacie JPEG, PNG lub GIF.",
	"xkcd":       "Nie udało się pobrać komiksu z xkcd.com. Szczegóły są w logach Poda.",
}

type server struct {
	store *store.Store
}

// item is a post as the page shows it.
type item struct {
	Nick     string
	Body     string
	Time     string
	Pod      string
	Version  string
	Color    string
	ImageURL string
}

type pageData struct {
	Nick    string
	Album   string
	Pod     string
	Version string
	Color   string
	System  string
	Message string
	DBError string
	Posts   []item
}

// chatItem is a chat message as the page script shows it.
type chatItem struct {
	Nick    string `json:"nick"`
	Body    string `json:"body"`
	Time    string `json:"time"`
	Version string `json:"version"`
	Color   string `json:"color"`
}

// Serve listens on PORT; the database is optional, so the page works before it is deployed.
func Serve() error {
	st, _ := store.Open()
	s := server{store: st}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", assets.Handler())
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("POST /nick", s.setNick)
	mux.HandleFunc("POST /wyloguj", s.logout)
	mux.HandleFunc("POST /posty", s.addPost)
	mux.HandleFunc("POST /xkcd", s.addComic)
	mux.HandleFunc("GET /zdjecie/{uid}", s.image)
	mux.HandleFunc("GET /czat", s.chat)
	mux.HandleFunc("POST /czat", s.addMessage)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok\n"))
	})

	srv := &http.Server{Addr: ":" + config.Port(), Handler: logRequests(mux)}

	// Kubernetes zatrzymuje Pod sygnałem SIGTERM: serwer kończy bieżące żądania i wychodzi z kodem 0,
	// więc zastąpiony Pod ma stan Completed, a nie Error.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		slog.Info("zatrzymywanie serwera")
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()

	slog.Info("serwer nasłuchuje", "port", config.Port(), "version", version.Number)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s server) index(w http.ResponseWriter, r *http.Request) {
	data := pageData{
		Nick:    nick(r),
		Album:   config.Album(),
		Pod:     config.Pod(),
		Version: version.Number,
		Color:   version.Color,
		System:  OSRelease(),
		Message: messages[r.URL.Query().Get("komunikat")],
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	data.Posts, data.DBError = s.posts(ctx)
	if err := page.Execute(w, data); err != nil {
		slog.Error("błąd generowania strony", "err", err)
	}
}

// posts returns the list and the database problem to show above it.
func (s server) posts(ctx context.Context) ([]item, string) {
	if s.store == nil {
		return nil, "Nie ustawiono zmiennej DB_HOST. Posty nie są zapisywane."
	}
	posts, err := s.store.Posts(ctx, 50)
	if err != nil {
		return nil, "Brak połączenia z bazą danych " + config.DBAddr() + "."
	}
	items := make([]item, 0, len(posts))
	for _, p := range posts {
		it := item{
			Nick:    p.Nick,
			Body:    p.Body,
			Time:    p.Created.In(warsaw).Format("02.01.2006 15:04"),
			Pod:     p.Pod,
			Version: p.Version,
			Color:   version.ColorOf(p.Version),
		}
		if p.HasImage {
			it.ImageURL = "/zdjecie/" + p.UID
		}
		items = append(items, it)
	}
	return items, ""
}

// chat returns the last messages, oldest first.
func (s server) chat(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	var answer struct {
		Messages []chatItem `json:"messages"`
		Error    string     `json:"error,omitempty"`
	}
	if s.store == nil {
		answer.Error = "Nie ustawiono zmiennej DB_HOST. Wiadomości nie są zapisywane."
	} else if local, err := s.store.Messages(ctx, 50); err != nil {
		answer.Error = "Brak połączenia z bazą danych " + config.DBAddr() + "."
	} else {
		for _, m := range local {
			answer.Messages = append(answer.Messages, chatItem{
				Nick:    m.Nick,
				Body:    m.Body,
				Time:    m.Created.In(warsaw).Format("15:04:05"),
				Version: m.Version,
				Color:   version.ColorOf(m.Version),
			})
		}
	}
	writeJSON(w, http.StatusOK, answer)
}

// addMessage saves a chat message.
func (s server) addMessage(w http.ResponseWriter, r *http.Request) {
	name := nick(r)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": messages["brak-nicku"]})
		return
	}
	body, err := post.Chat(r.FormValue("tresc"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Wiadomość musi mieć od 1 do 300 znaków."})
		return
	}
	if s.store == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": messages["baza"]})
		return
	}
	m := store.Message{UID: post.NewUID(), Nick: name, Body: body, Pod: config.Pod(), Version: version.Number}
	if err := s.store.AddMessage(r.Context(), m); err != nil {
		slog.Error("błąd zapisu wiadomości", "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": messages["baza"]})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"uid": m.UID})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (s server) setNick(w http.ResponseWriter, r *http.Request) {
	name, err := post.Nick(r.FormValue("nick"))
	if err != nil {
		redirect(w, r, "nick")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: "nick", Value: url.QueryEscape(name), Path: "/",
		MaxAge: 30 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
	redirect(w, r, "")
}

func (s server) logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "nick", Path: "/", MaxAge: -1})
	redirect(w, r, "")
}

func (s server) addPost(w http.ResponseWriter, r *http.Request) {
	name := nick(r)
	if name == "" {
		redirect(w, r, "brak-nicku")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, post.MaxImage+64<<10)
	if err := r.ParseMultipartForm(post.MaxImage); err != nil {
		redirect(w, r, "rozmiar")
		return
	}
	image, imageType, err := uploadedImage(r)
	if err != nil {
		redirect(w, r, code(err))
		return
	}
	body, err := post.Body(r.FormValue("tresc"), len(image) > 0)
	if err != nil {
		redirect(w, r, "tresc")
		return
	}
	s.save(w, r, store.Post{Nick: name, Body: body, Image: image, ImageType: imageType})
}

// addComic posts a random xkcd comic; without internet access the rest of the app still works.
func (s server) addComic(w http.ResponseWriter, r *http.Request) {
	name := nick(r)
	if name == "" {
		redirect(w, r, "brak-nicku")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	comic, err := xkcd.Random(ctx)
	if err != nil {
		slog.Error("błąd pobierania z API", "api", "xkcd.com", "err", err)
		redirect(w, r, "xkcd")
		return
	}
	slog.Info("pobrano komiks xkcd", "num", comic.Num, "title", comic.Title)
	s.save(w, r, store.Post{Nick: name, Body: comic.Text(), Image: comic.Image, ImageType: comic.ImageType})
}

// save fills in the fields every post carries and stores it.
func (s server) save(w http.ResponseWriter, r *http.Request, p store.Post) {
	if s.store == nil {
		redirect(w, r, "baza")
		return
	}
	p.UID, p.Pod, p.Version = post.NewUID(), config.Pod(), version.Number
	if err := s.store.Add(r.Context(), p); err != nil {
		slog.Error("błąd zapisu posta", "err", err)
		redirect(w, r, "baza")
		return
	}
	slog.Info("dodano post", "nick", p.Nick, "image", len(p.Image) > 0)
	redirect(w, r, "")
}

func (s server) image(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		http.NotFound(w, r)
		return
	}
	data, contentType, err := s.store.Image(r.Context(), r.PathValue("uid"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=86400, immutable")
	w.Write(data)
}

// uploadedImage returns no image when the form has no file, which is allowed.
func uploadedImage(r *http.Request) ([]byte, string, error) {
	file, _, err := r.FormFile("zdjecie")
	if errors.Is(err, http.ErrMissingFile) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	defer file.Close()
	data, err := post.ReadImage(file)
	if err != nil || len(data) == 0 {
		return nil, "", err
	}
	contentType, err := post.CheckImage(data)
	return data, contentType, err
}

func code(err error) string {
	switch {
	case errors.Is(err, post.ErrImageSize):
		return "rozmiar"
	case errors.Is(err, post.ErrImageType):
		return "typ"
	default:
		return "tresc"
	}
}

// redirect after POST, so refreshing the page does not send the form again.
func redirect(w http.ResponseWriter, r *http.Request, message string) {
	target := "/"
	if message != "" {
		target += "?komunikat=" + message
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func nick(r *http.Request) string {
	c, err := r.Cookie("nick")
	if err != nil {
		return ""
	}
	value, err := url.QueryUnescape(c.Value)
	if err != nil {
		return ""
	}
	name, _ := post.Nick(value)
	return name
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
		// pomija w logach /healthz, który sondy odpytują co kilka sekund
		if r.URL.Path != "/healthz" {
			slog.Info("żądanie HTTP", "method", r.Method, "path", r.URL.Path,
				"status", rec.status, "duration", time.Since(start).Round(time.Microsecond))
		}
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

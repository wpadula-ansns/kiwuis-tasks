// Package web serves Studentownia: a single list of posts with text and images, written under a nick,
// and a chat. With ADRES_SERWERA_SALI set, posts and messages go also to the classroom server,
// and the list mixes local entries with those from the classroom.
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
	"slices"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // the ubuntu base image has no time zone files

	"github.com/storm-legacy/kiwuis-labs/internal/assets"
	"github.com/storm-legacy/kiwuis-labs/internal/config"
	"github.com/storm-legacy/kiwuis-labs/internal/hub"
	"github.com/storm-legacy/kiwuis-labs/internal/post"
	"github.com/storm-legacy/kiwuis-labs/internal/sala"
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
	sala  *sala.Client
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
	Source   string
	created  time.Time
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
	Hub     string
	HubOK   bool
	Posts   []item
}

// chatItem is a chat message as the page script shows it.
type chatItem struct {
	Nick    string `json:"nick"`
	Body    string `json:"body"`
	Time    string `json:"time"`
	Version string `json:"version"`
	Color   string `json:"color"`
	Source  string `json:"source"`
	created time.Time
}

// Serve listens on PORT; the database is optional, so the page works before it is deployed.
func Serve() error {
	st, _ := store.Open()
	s := server{store: st, sala: sala.New(config.HubAddr())}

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
	data.Hub, data.HubOK = s.hubStatus()
	if err := page.Execute(w, data); err != nil {
		slog.Error("błąd generowania strony", "err", err)
	}
}

// posts returns the local list mixed with the classroom list, and the database problem to show above it.
func (s server) posts(ctx context.Context) ([]item, string) {
	var local []store.Post
	var dbError string
	if s.store == nil {
		dbError = "Nie ustawiono zmiennej DB_HOST. Posty nie są zapisywane."
	} else if posts, err := s.store.Posts(ctx, 50); err != nil {
		dbError = "Brak połączenia z bazą danych " + config.DBAddr() + "."
	} else {
		local = posts
	}

	var remote []hub.Post
	if s.sala != nil {
		remote, _ = s.sala.Posts(ctx)
	}
	inHub := map[string]bool{}
	for _, r := range remote {
		inHub[r.UID] = true
	}

	items := make([]item, 0, len(local)+len(remote))
	for _, p := range local {
		it := newItem(p.Nick, p.Body, p.Pod, p.Version, p.Created, "lokalnie")
		if inHub[p.UID] {
			it.Source = "lokalnie i w sali"
		}
		if p.HasImage {
			it.ImageURL = "/zdjecie/" + p.UID
		}
		items = append(items, it)
		delete(inHub, p.UID)
	}
	for _, r := range remote {
		if !inHub[r.UID] {
			continue // the same post is already on the list as a local one
		}
		it := newItem(r.Nick, r.Body, r.Pod, r.Version, r.Created, "sala")
		if r.Image {
			it.ImageURL = s.sala.ImageURL(r.UID)
		}
		items = append(items, it)
	}
	slices.SortFunc(items, func(a, b item) int { return b.created.Compare(a.created) })
	return items[:min(len(items), 50)], dbError
}

func newItem(nick, body, pod, ver string, created time.Time, source string) item {
	return item{
		Nick:    nick,
		Body:    body,
		Time:    created.In(warsaw).Format("02.01.2006 15:04"),
		Pod:     pod,
		Version: ver,
		Color:   version.ColorOf(ver),
		Source:  source,
		created: created,
	}
}

// hubStatus describes the connection to the classroom server above the list.
func (s server) hubStatus() (string, bool) {
	switch {
	case s.sala == nil:
		return "Nie ustawiono zmiennej ADRES_SERWERA_SALI. Widać tylko wpisy z tej aplikacji.", false
	case s.sala.Down():
		return "Serwer w sali " + s.sala.Addr() + " nie odpowiada. Widać tylko wpisy z tej aplikacji.", false
	default:
		return "Połączono z serwerem w sali " + s.sala.Addr() + ".", true
	}
}

// chat returns the local messages mixed with the classroom ones, oldest first.
func (s server) chat(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	var answer struct {
		Messages []chatItem `json:"messages"`
		Error    string     `json:"error,omitempty"`
	}
	seen := map[string]bool{}
	if s.store == nil {
		answer.Error = "Nie ustawiono zmiennej DB_HOST. Wiadomości nie są zapisywane."
	} else if local, err := s.store.Messages(ctx, 50); err != nil {
		answer.Error = "Brak połączenia z bazą danych " + config.DBAddr() + "."
	} else {
		for _, m := range local {
			seen[m.UID] = true
			answer.Messages = append(answer.Messages, newChatItem(m.Nick, m.Body, m.Version, m.Created, "lokalnie"))
		}
	}
	if s.sala != nil {
		remote, _ := s.sala.Messages(ctx)
		for _, m := range remote {
			if !seen[m.UID] {
				answer.Messages = append(answer.Messages, newChatItem(m.Nick, m.Body, m.Version, m.Created, "sala"))
			}
		}
	}
	slices.SortFunc(answer.Messages, func(a, b chatItem) int { return a.created.Compare(b.created) })
	answer.Messages = answer.Messages[max(0, len(answer.Messages)-50):]
	writeJSON(w, http.StatusOK, answer)
}

func newChatItem(nick, body, ver string, created time.Time, source string) chatItem {
	return chatItem{
		Nick:    nick,
		Body:    body,
		Time:    created.In(warsaw).Format("15:04:05"),
		Version: ver,
		Color:   version.ColorOf(ver),
		Source:  source,
		created: created,
	}
}

// addMessage saves a chat message and sends it to the classroom server, when one is set.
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
	if s.sala != nil {
		if err := s.sala.SendMessage(r.Context(), m); err != nil {
			slog.Warn("wiadomość nie trafiła do sali", "err", err)
		}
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
	if s.sala != nil {
		if err := s.sala.SendPost(r.Context(), p); err != nil {
			slog.Warn("post nie trafił do sali", "err", err)
		}
	}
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

package hub

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // the ubuntu base image has no time zone files

	"github.com/storm-legacy/kiwuis-labs/internal/assets"
	"github.com/storm-legacy/kiwuis-labs/internal/config"
	"github.com/storm-legacy/kiwuis-labs/internal/post"
	"github.com/storm-legacy/kiwuis-labs/internal/version"
)

//go:embed templates
var templates embed.FS

var warsaw, _ = time.LoadLocation("Europe/Warsaw")

var page = template.Must(template.New("hub.html").Funcs(template.FuncMap{
	"color": version.ColorOf,
	"time":  func(t time.Time) string { return t.In(warsaw).Format("15:04:05") },
}).ParseFS(templates, "templates/hub.html"))

type server struct {
	store     *store
	postLimit *limiter
	chatLimit *limiter
}

// Serve listens on PORT. Limits: 6 posts and 20 chat messages per minute from one address,
// an image up to 1 MB, a post up to 500 and a message up to 300 characters.
func Serve() error {
	st, err := openStore()
	if err != nil {
		return err
	}
	s := server{store: st, postLimit: newLimiter(6), chatLimit: newLimiter(20)}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", assets.Handler())
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("GET /api/posty", s.listPosts)
	mux.HandleFunc("POST /api/posty", s.addPost)
	mux.HandleFunc("GET /api/czat", s.listMessages)
	mux.HandleFunc("POST /api/czat", s.addMessage)
	mux.HandleFunc("GET /zdjecie/{uid}", s.image)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok\n"))
	})

	srv := &http.Server{Addr: ":" + config.Port(), Handler: mux}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()

	slog.Info("serwer sali nasłuchuje", "port", config.Port())
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// index is the read-only page for the projector; it reloads every 5 seconds.
func (s server) index(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	var data struct {
		Posts    []Post
		Messages []Message
		Versions []versionCount
		Error    string
	}
	var err error
	if data.Posts, err = s.store.posts(ctx, 30); err == nil {
		if data.Messages, err = s.store.messages(ctx, 30); err == nil {
			data.Versions, err = s.store.versions(ctx)
		}
	}
	if err != nil {
		data.Error = "Brak połączenia z bazą danych " + config.DBAddr() + "."
	}
	if err := page.Execute(w, data); err != nil {
		slog.Error("błąd generowania strony", "err", err)
	}
}

func (s server) listPosts(w http.ResponseWriter, r *http.Request) {
	posts, err := s.store.posts(r.Context(), 50)
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "brak połączenia z bazą danych")
		return
	}
	writeJSON(w, http.StatusOK, posts)
}

func (s server) addPost(w http.ResponseWriter, r *http.Request) {
	addr := clientAddr(r)
	if !s.postLimit.allow(addr) {
		fail(w, http.StatusTooManyRequests, "za dużo postów, spróbuj za minutę")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, post.MaxImage+64<<10)
	if err := r.ParseMultipartForm(post.MaxImage); err != nil {
		fail(w, http.StatusBadRequest, post.ErrImageSize.Error())
		return
	}
	p, err := common(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	image, imageType, err := uploadedImage(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if p.Body, err = post.Body(r.FormValue("body"), len(image) > 0); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.addPost(r.Context(), Post{UID: p.UID, Nick: p.Nick, Body: p.Body, Pod: p.Pod, Version: p.Version}, image, imageType, addr); err != nil {
		fail(w, http.StatusServiceUnavailable, "brak połączenia z bazą danych")
		return
	}
	slog.Info("nowy post", "nick", p.Nick, "pod", p.Pod, "version", p.Version, "addr", addr)
	writeJSON(w, http.StatusCreated, map[string]string{"uid": p.UID})
}

func (s server) listMessages(w http.ResponseWriter, r *http.Request) {
	messages, err := s.store.messages(r.Context(), 50)
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "brak połączenia z bazą danych")
		return
	}
	writeJSON(w, http.StatusOK, messages)
}

func (s server) addMessage(w http.ResponseWriter, r *http.Request) {
	addr := clientAddr(r)
	if !s.chatLimit.allow(addr) {
		fail(w, http.StatusTooManyRequests, "za dużo wiadomości, spróbuj za minutę")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	m, err := common(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if m.Body, err = post.Chat(r.FormValue("body")); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.addMessage(r.Context(), m, addr); err != nil {
		fail(w, http.StatusServiceUnavailable, "brak połączenia z bazą danych")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"uid": m.UID})
}

// common reads the fields a post and a message share.
func common(r *http.Request) (Message, error) {
	var m Message
	var err error
	if m.Nick, err = post.Nick(r.FormValue("nick")); err != nil {
		return m, err
	}
	m.UID, m.Pod, m.Version = r.FormValue("uid"), r.FormValue("pod"), r.FormValue("version")
	if m.UID == "" || len(m.UID) > 64 || m.Pod == "" || len(m.Pod) > 253 || m.Version == "" || len(m.Version) > 16 {
		return m, errors.New("brak pól uid, pod lub version")
	}
	return m, nil
}

func uploadedImage(r *http.Request) ([]byte, string, error) {
	file, _, err := r.FormFile("image")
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

func (s server) image(w http.ResponseWriter, r *http.Request) {
	data, contentType, err := s.store.image(r.Context(), r.PathValue("uid"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=86400, immutable")
	w.Write(data)
}

func clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

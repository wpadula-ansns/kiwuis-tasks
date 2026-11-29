// Command app serves a page with the student's album number read from NUMER_ALBUMU
// and the base system of the container image read from /etc/os-release.
// When API_URL points to another instance of the app, the page also shows that instance's data.
//
// Usage: app [serve | info | healthcheck | get URL]
//
//	serve        start the web server on PORT (default 8080), the default without arguments
//	info         print the album number, base system and port, then exit
//	healthcheck  exit 0 when the server on PORT answers /healthz, 1 otherwise
//	get URL      print the response to GET URL, exit 1 when the connection fails
package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed templates static
var content embed.FS

var page = template.Must(template.ParseFS(content, "templates/index.html"))

var client = http.Client{Timeout: 2 * time.Second}

var requests atomic.Int64

type info struct {
	Album    string `json:"album"`
	Hostname string `json:"hostname"`
	System   string `json:"system"`
	Port     string `json:"port"`
	Requests int64  `json:"requests"`
}

type peer struct {
	URL       string
	Addresses []string
	Info      info
	Error     string
}

type pageData struct {
	info
	Peer *peer
}

func main() {
	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	switch {
	case command == "serve":
		serve()
	case command == "info":
		fmt.Printf("Numer albumu: %s\nSystem bazowy: %s\nPort: %s\n", album(), osRelease(), port())
	case command == "healthcheck":
		os.Exit(healthcheck())
	case command == "get" && len(os.Args) == 3:
		os.Exit(get(os.Args[2]))
	default:
		fmt.Fprintf(os.Stderr, "nieznane polecenie %q, dostępne: serve, info, healthcheck, get URL\n", command)
		os.Exit(2)
	}
}

func port() string {
	if p := os.Getenv("PORT"); p != "" {
		return p
	}
	return "8080"
}

func album() string {
	return strings.TrimSpace(os.Getenv("NUMER_ALBUMU"))
}

func apiURL() string {
	return strings.TrimSuffix(os.Getenv("API_URL"), "/")
}

func serve() {
	static, err := fs.Sub(content, "static")
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.HandleFunc("GET /{$}", index)
	mux.HandleFunc("GET /api/info", apiInfo)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok\n"))
	})

	log.Printf("listening on :%s", port())
	log.Fatal(http.ListenAndServe(":"+port(), logRequests(mux)))
}

func currentInfo() info {
	hostname, _ := os.Hostname()
	return info{
		Album:    album(),
		Hostname: hostname,
		System:   osRelease(),
		Port:     port(),
		Requests: requests.Add(1),
	}
}

func index(w http.ResponseWriter, r *http.Request) {
	data := pageData{info: currentInfo()}
	if apiURL() != "" {
		data.Peer = fetchPeer(r.Context(), apiURL())
	}
	if err := page.Execute(w, data); err != nil {
		log.Printf("render: %v", err)
	}
}

func apiInfo(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(currentInfo()); err != nil {
		log.Printf("encode: %v", err)
	}
}

// fetchPeer resolves the host before connecting, so the page shows whether DNS or the connection failed.
func fetchPeer(ctx context.Context, baseURL string) *peer {
	result := &peer{URL: baseURL}
	u, err := url.Parse(baseURL)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Addresses, err = net.DefaultResolver.LookupHost(ctx, u.Hostname())
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Info, err = fetchInfo(baseURL + "/api/info")
	if err != nil {
		result.Error = err.Error()
	}
	return result
}

func fetchInfo(rawURL string) (info, error) {
	var result info
	resp, err := client.Get(rawURL)
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return result, fmt.Errorf("%s odpowiedział %s", rawURL, resp.Status)
	}
	err = json.NewDecoder(resp.Body).Decode(&result)
	return result, err
}

// healthcheck asks the running server for /healthz, so HEALTHCHECK works on any base image without curl.
func healthcheck() int {
	resp, err := client.Get("http://localhost:" + port() + "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, resp.Status)
		return 1
	}
	fmt.Println("ok")
	return 0
}

// get replaces curl, which the ubuntu base image does not ship.
func get(rawURL string) int {
	resp, err := client.Get(rawURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer resp.Body.Close()
	fmt.Println(resp.Status)
	io.Copy(os.Stdout, resp.Body)
	return 0
}

// osRelease returns PRETTY_NAME from /etc/os-release, the file every current distribution ships.
func osRelease() string {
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
		log.Printf("%s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

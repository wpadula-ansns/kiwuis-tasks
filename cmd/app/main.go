// Command app serves Studentownia, a single list of posts with text and images,
// saved in PostgreSQL when DB_HOST is set. A button posts a random xkcd comic.
//
// Usage: app [serve | info | healthcheck | get URL]
//
//	serve        start the web server on PORT (default 8080), the default without arguments
//	info         print the version, album number, base system and port, then exit
//	healthcheck  exit 0 when the server on PORT answers /healthz, 1 otherwise
//	get URL      print the response to GET URL, exit 1 when the connection fails
package main

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/storm-legacy/kiwuis-labs/internal/config"
	"github.com/storm-legacy/kiwuis-labs/internal/version"
	"github.com/storm-legacy/kiwuis-labs/internal/web"
)

var client = http.Client{Timeout: 3 * time.Second}

func main() {
	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	switch {
	case command == "serve":
		// Logi w formacie logfmt z poziomem: time=… level=INFO msg="…" klucz=wartość
		slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
		if err := web.Serve(); err != nil {
			slog.Error("serwer zakończył działanie", "err", err)
			os.Exit(1)
		}
	case command == "info":
		fmt.Printf("Wersja: %s\nNumer albumu: %s\nSystem bazowy: %s\nPort: %s\n",
			version.Number, config.Album(), web.OSRelease(), config.Port())
	case command == "healthcheck":
		os.Exit(healthcheck())
	case command == "get" && len(os.Args) == 3:
		os.Exit(get(os.Args[2]))
	default:
		fmt.Fprintf(os.Stderr, "nieznane polecenie %q, dostępne: serve, info, healthcheck, get URL\n", command)
		os.Exit(2)
	}
}

// healthcheck asks the running server for /healthz, so HEALTHCHECK works on any base image without curl.
func healthcheck() int {
	resp, err := client.Get("http://localhost:" + config.Port() + "/healthz")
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

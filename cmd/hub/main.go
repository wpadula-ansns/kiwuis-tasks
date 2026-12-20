// Command hub is the classroom server of Studentownia. The teacher runs it with compose.hub.yaml
// and writes its address on the board; the students' apps from version v0.2 send posts and chat
// messages to it. The apps work without it, because it runs only during the classes.
package main

import (
	"log/slog"
	"os"

	"github.com/storm-legacy/kiwuis-labs/internal/hub"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err := hub.Serve(); err != nil {
		slog.Error("serwer zakończył działanie", "err", err)
		os.Exit(1)
	}
}

// Package cache przechowuje wyniki wolnego zapytania w Valkey.
package cache

// Wyjątkowo komentarze w tym pliku są po polsku i opisują każdy krok,
// żeby student mógł prześledzić, jak działa pamięć podręczna (cache).

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/storm-legacy/kiwuis-labs/internal/config"
	"github.com/storm-legacy/kiwuis-labs/internal/database"
)

// cacheTTL to czas, po którym Valkey sam usuwa zapisany wynik.
// Po jego upływie aplikacja znów pyta bazę danych i zapisuje świeży wynik.
const cacheTTL = 10 * time.Minute

// Cache to połączenie z Valkey. Wartość nil oznacza pracę bez cache, a metody obsługują ją same.
type Cache struct {
	client *redis.Client
}

// redisLogger przekazuje komunikaty klienta Redis do slog na poziomie DEBUG,
// bo te same błędy aplikacja zapisuje już we własnych logach.
type redisLogger struct{}

func (redisLogger) Printf(ctx context.Context, format string, v ...any) {
	slog.DebugContext(ctx, fmt.Sprintf(format, v...))
}

func init() {
	redis.SetLogger(redisLogger{})
}

// Open łączy aplikację z Valkey pod adresem CACHE_HOST:CACHE_PORT.
// Gdy zmienna CACHE_HOST jest pusta, zwraca nil i aplikacja działa bez cache.
func Open() *Cache {
	host := config.Get("CACHE_HOST", "")
	if host == "" {
		slog.Warn("nie ustawiono zmiennej CACHE_HOST, zapytania trafiają prosto do bazy danych")
		return nil
	}
	addr := net.JoinHostPort(host, config.Get("CACHE_PORT", "6379"))

	// Valkey rozumie ten sam protokół co Redis, dlatego wystarcza zwykły klient Redis.
	// Jedna próba połączenia z krótkim limitem czasu: niedziałający cache nie spowalnia strony.
	client := redis.NewClient(&redis.Options{Addr: addr, DialTimeout: time.Second, DialerRetries: 1, MaxRetries: -1})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		slog.Warn("brak połączenia z cache", "addr", addr, "err", err)
	} else {
		slog.Info("połączono z cache", "addr", addr)
	}
	return &Cache{client: client}
}

// Query zwraca wynik zapytania dla numeru albumu, najpierw z cache, a dopiero potem z bazy danych.
// Czas mierzy całą operację, więc na stronie widać różnicę między odczytem z cache i z bazy.
func (c *Cache) Query(ctx context.Context, db *database.DB, album string) database.Result {
	start := time.Now()
	if !database.ValidAlbum(album) {
		return database.Result{Album: album, Error: "Wpisz numer albumu złożony z cyfr."}
	}

	// Klucz zawiera numer albumu, bo każdy numer daje inny wynik.
	key := "zapytanie:" + album

	// Krok 1: sprawdź, czy wynik jest już w cache.
	if result, ok := c.get(ctx, key); ok {
		result.Source = "cache"
		result.Duration = time.Since(start).Round(time.Microsecond)
		return result
	}

	// Krok 2: wyniku nie ma w cache, więc wykonaj wolne zapytanie do bazy danych.
	result, err := db.Run(ctx, album)
	result.Duration = time.Since(start).Round(time.Microsecond)
	if err != nil {
		// Szczegóły błędu trafiają do logów kontenera (docker compose logs), a strona pokazuje ogólny komunikat.
		slog.Error("błąd bazy danych", "err", err)
		result.Error = "Nie udało się pobrać danych z bazy danych. Sprawdź logi kontenera aplikacji."
		return result
	}

	// Krok 3: zapisz wynik w cache, żeby kolejne zapytanie o ten sam numer albumu nie trafiło do bazy.
	c.set(ctx, key, result)
	return result
}

// get odczytuje wynik zapisany jako JSON. Zwraca false, gdy klucza nie ma (cache miss) albo cache nie działa.
func (c *Cache) get(ctx context.Context, key string) (database.Result, bool) {
	var result database.Result
	if c == nil {
		return result, false
	}
	data, err := c.client.Get(ctx, key).Bytes()
	if err == redis.Nil {
		// redis.Nil oznacza brak klucza, czyli zwykły cache miss, a nie awarię.
		return result, false
	}
	if err != nil {
		// Awaria cache nie blokuje aplikacji: zapytanie trafi do bazy danych.
		slog.Error("błąd cache", "err", err)
		return result, false
	}
	if err := json.Unmarshal(data, &result); err != nil {
		slog.Error("błąd cache", "err", err)
		return result, false
	}
	return result, true
}

// set zapisuje wynik jako JSON z czasem życia cacheTTL.
func (c *Cache) set(ctx context.Context, key string, result database.Result) {
	if c == nil {
		return
	}
	data, err := json.Marshal(result)
	if err != nil {
		slog.Error("błąd cache", "err", err)
		return
	}
	if err := c.client.Set(ctx, key, data, cacheTTL).Err(); err != nil {
		slog.Error("błąd cache", "err", err)
	}
}

// Package store keeps posts in PostgreSQL. Images are stored in the database too,
// so the only data that must survive a restart is the database volume.
package store

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/storm-legacy/kiwuis-labs/internal/config"
)

// ErrNotConfigured means DB_HOST is empty: the page works, but posts are not saved.
var ErrNotConfigured = errors.New("nie ustawiono zmiennej DB_HOST")

// Post is one entry of the list. Image is filled only by Image, the list carries HasImage.
type Post struct {
	UID       string
	Nick      string
	Body      string
	Pod       string
	Version   string
	Created   time.Time
	HasImage  bool
	Image     []byte
	ImageType string
}

type Store struct {
	pool  *pgxpool.Pool
	mu    sync.Mutex
	ready bool
}

const schema = `
CREATE TABLE IF NOT EXISTS posty (
	id          bigserial PRIMARY KEY,
	uid         text UNIQUE NOT NULL,
	nick        text NOT NULL,
	tresc       text NOT NULL DEFAULT '',
	zdjecie     bytea,
	typ_zdjecia text,
	pod         text NOT NULL,
	wersja      text NOT NULL,
	utworzono   timestamptz NOT NULL DEFAULT now()
)`

// Open does not connect yet: the pool connects on first use, so the app starts before the database.
func Open() (*Store, error) {
	if config.DBHost() == "" {
		slog.Warn("baza danych wyłączona", "err", ErrNotConfigured)
		return nil, ErrNotConfigured
	}
	pool, err := pgxpool.New(context.Background(), config.DBURL())
	if err != nil {
		return nil, err
	}
	return &Store{pool: pool}, nil
}

// init creates the table on the first successful connection, also after the database Pod restarts.
func (s *Store) init(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready {
		return nil
	}
	if _, err := s.pool.Exec(ctx, schema); err != nil {
		slog.Warn("brak połączenia z bazą danych", "addr", config.DBAddr(), "err", err)
		return err
	}
	slog.Info("połączono z bazą danych", "addr", config.DBAddr())
	s.ready = true
	return nil
}

// Exec runs a statement after init, for tables added by later versions of the app.
func (s *Store) Exec(ctx context.Context, sql string, args ...any) error {
	if err := s.init(ctx); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, sql, args...)
	return err
}

// Query runs a query after init.
func (s *Store) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if err := s.init(ctx); err != nil {
		return nil, err
	}
	return s.pool.Query(ctx, sql, args...)
}

// Posts returns the newest posts without image data.
func (s *Store) Posts(ctx context.Context, limit int) ([]Post, error) {
	rows, err := s.Query(ctx, `SELECT uid, nick, tresc, pod, wersja, utworzono, zdjecie IS NOT NULL
		FROM posty ORDER BY utworzono DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Post, error) {
		var p Post
		err := row.Scan(&p.UID, &p.Nick, &p.Body, &p.Pod, &p.Version, &p.Created, &p.HasImage)
		return p, err
	})
}

// Add saves a post; a post with a known UID is skipped.
func (s *Store) Add(ctx context.Context, p Post) error {
	var image, imageType any
	if len(p.Image) > 0 {
		image, imageType = p.Image, p.ImageType
	}
	return s.Exec(ctx, `INSERT INTO posty (uid, nick, tresc, zdjecie, typ_zdjecia, pod, wersja)
		VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (uid) DO NOTHING`,
		p.UID, p.Nick, p.Body, image, imageType, p.Pod, p.Version)
}

// Image returns the image of a post and its content type.
func (s *Store) Image(ctx context.Context, uid string) ([]byte, string, error) {
	if err := s.init(ctx); err != nil {
		return nil, "", err
	}
	var data []byte
	var contentType string
	err := s.pool.QueryRow(ctx, `SELECT zdjecie, typ_zdjecia FROM posty WHERE uid = $1 AND zdjecie IS NOT NULL`,
		uid).Scan(&data, &contentType)
	return data, contentType, err
}

// Message is a chat message.
type Message struct {
	UID     string
	Nick    string
	Body    string
	Pod     string
	Version string
	Created time.Time
}

// chatSchema is created on first use, so a database from v0.1 gets the table after the update.
const chatSchema = `
CREATE TABLE IF NOT EXISTS czat (
	id        bigserial PRIMARY KEY,
	uid       text UNIQUE NOT NULL,
	nick      text NOT NULL,
	tresc     text NOT NULL,
	pod       text NOT NULL,
	wersja    text NOT NULL,
	utworzono timestamptz NOT NULL DEFAULT now()
)`

// AddMessage saves a chat message.
func (s *Store) AddMessage(ctx context.Context, m Message) error {
	if err := s.Exec(ctx, chatSchema); err != nil {
		return err
	}
	return s.Exec(ctx, `INSERT INTO czat (uid, nick, tresc, pod, wersja) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (uid) DO NOTHING`, m.UID, m.Nick, m.Body, m.Pod, m.Version)
}

// Messages returns the newest messages, oldest first, as a chat shows them.
func (s *Store) Messages(ctx context.Context, limit int) ([]Message, error) {
	if err := s.Exec(ctx, chatSchema); err != nil {
		return nil, err
	}
	rows, err := s.Query(ctx, `SELECT uid, nick, tresc, pod, wersja, utworzono FROM
		(SELECT * FROM czat ORDER BY utworzono DESC LIMIT $1) t ORDER BY utworzono`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Message, error) {
		var m Message
		err := row.Scan(&m.UID, &m.Nick, &m.Body, &m.Pod, &m.Version, &m.Created)
		return m, err
	})
}

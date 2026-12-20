package hub

import (
	"context"
	"log/slog"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/storm-legacy/kiwuis-labs/internal/config"
)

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
	adres       text NOT NULL,
	utworzono   timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS czat (
	id        bigserial PRIMARY KEY,
	uid       text UNIQUE NOT NULL,
	nick      text NOT NULL,
	tresc     text NOT NULL,
	pod       text NOT NULL,
	wersja    text NOT NULL,
	adres     text NOT NULL,
	utworzono timestamptz NOT NULL DEFAULT now()
)`

type store struct {
	pool  *pgxpool.Pool
	mu    sync.Mutex
	ready bool
}

func openStore() (*store, error) {
	pool, err := pgxpool.New(context.Background(), config.DBURL())
	if err != nil {
		return nil, err
	}
	return &store{pool: pool}, nil
}

// init creates the tables on the first successful connection, because the database may start later.
func (s *store) init(ctx context.Context) error {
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

func (s *store) addPost(ctx context.Context, p Post, image []byte, imageType, addr string) error {
	if err := s.init(ctx); err != nil {
		return err
	}
	var img, typ any
	if len(image) > 0 {
		img, typ = image, imageType
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO posty (uid, nick, tresc, zdjecie, typ_zdjecia, pod, wersja, adres)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (uid) DO NOTHING`,
		p.UID, p.Nick, p.Body, img, typ, p.Pod, p.Version, addr)
	return err
}

func (s *store) posts(ctx context.Context, limit int) ([]Post, error) {
	if err := s.init(ctx); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT uid, nick, tresc, pod, wersja, utworzono, zdjecie IS NOT NULL
		FROM posty ORDER BY utworzono DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Post, error) {
		var p Post
		err := row.Scan(&p.UID, &p.Nick, &p.Body, &p.Pod, &p.Version, &p.Created, &p.Image)
		return p, err
	})
}

func (s *store) image(ctx context.Context, uid string) ([]byte, string, error) {
	if err := s.init(ctx); err != nil {
		return nil, "", err
	}
	var data []byte
	var contentType string
	err := s.pool.QueryRow(ctx, `SELECT zdjecie, typ_zdjecia FROM posty WHERE uid = $1 AND zdjecie IS NOT NULL`,
		uid).Scan(&data, &contentType)
	return data, contentType, err
}

func (s *store) addMessage(ctx context.Context, m Message, addr string) error {
	if err := s.init(ctx); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO czat (uid, nick, tresc, pod, wersja, adres)
		VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (uid) DO NOTHING`,
		m.UID, m.Nick, m.Body, m.Pod, m.Version, addr)
	return err
}

// messages returns the newest messages, oldest first, as a chat shows them.
func (s *store) messages(ctx context.Context, limit int) ([]Message, error) {
	if err := s.init(ctx); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT uid, nick, tresc, pod, wersja, utworzono FROM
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

// versionCount is the number of Pods that wrote in the last hour, per app version.
type versionCount struct {
	Version string
	Pods    int
}

func (s *store) versions(ctx context.Context) ([]versionCount, error) {
	if err := s.init(ctx); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT wersja, count(DISTINCT pod) FROM
		(SELECT wersja, pod FROM posty WHERE utworzono > now() - interval '1 hour'
		 UNION ALL SELECT wersja, pod FROM czat WHERE utworzono > now() - interval '1 hour') t
		GROUP BY wersja ORDER BY wersja`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (versionCount, error) {
		var v versionCount
		err := row.Scan(&v.Version, &v.Pods)
		return v, err
	})
}

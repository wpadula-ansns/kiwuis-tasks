// Package database runs the slow query in MySQL or PostgreSQL, chosen by DB_DRIVER.
package database

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/storm-legacy/kiwuis-labs/internal/config"
)

// slowQuery groups every pair of rows of liczby (CROSS JOIN), so its time grows with the square of the table size.
// The album number picks the shift ($1) and the divisor ($2), so each student gets different groups.
const slowQuery = `SELECT (x.v * y.v + $1) % 10 AS grupa,
  COUNT(*) AS liczba,
  ROUND(AVG((x.v + y.v) % $2), 2) AS srednia
FROM liczby x CROSS JOIN liczby y
GROUP BY grupa
ORDER BY liczba DESC, grupa
LIMIT 5`

var ErrNotConfigured = errors.New("nie ustawiono zmiennej DB_HOST")

type DB struct {
	conn   *sql.DB
	driver string
	query  string
	info   atomic.Pointer[ServerInfo]
}

// ServerInfo describes the database server the app is connected to, shown in the log and on the page.
type ServerInfo struct {
	Version  string
	Database string
	User     string
	Server   string
}

// Row is one group of the slow query. Average is text, because MySQL and PostgreSQL return it as a decimal.
type Row struct {
	Group   int64
	Count   int64
	Average string
}

type Result struct {
	Album    string
	Rows     []Row
	Source   string
	Duration time.Duration
	Error    string
}

// Open returns nil when DB_HOST is not set, so the page works without a database.
func Open() *DB {
	if config.Get("DB_HOST", "") == "" {
		slog.Warn("baza danych wyłączona", "err", ErrNotConfigured)
		return nil
	}

	driver := config.Get("DB_DRIVER", "mysql")
	db := &DB{driver: driver}
	var err error
	switch driver {
	case "mysql":
		db.conn, err = sql.Open("mysql", mysqlDSN())
		db.query = strings.NewReplacer("$1", "?", "$2", "?").Replace(slowQuery)
	case "postgres":
		db.conn, err = sql.Open("pgx", postgresDSN())
		db.query = slowQuery
	default:
		err = errors.New("DB_DRIVER musi mieć wartość mysql albo postgres, a ma " + driver)
	}
	if err != nil {
		slog.Error("błąd konfiguracji bazy danych", "err", err)
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := db.conn.PingContext(ctx); err != nil {
		slog.Warn("brak połączenia z bazą danych", "addr", dbAddr(driver), "driver", driver, "err", err)
	} else {
		slog.Info("połączono z bazą danych", "addr", dbAddr(driver), "driver", driver)
		db.loadInfo(ctx)
	}
	return db
}

// serverInfo asks the server who it is, so the log and the page show which database the app really uses.
var serverInfo = map[string]string{
	"mysql": "SELECT VERSION(), DATABASE(), CURRENT_USER(), @@hostname",
	"postgres": `SELECT current_setting('server_version'), current_database(), current_user,
  COALESCE(host(inet_server_addr()), '')`,
}

// loadInfo reads ServerInfo once. Run calls it again when the database was down at startup.
func (db *DB) loadInfo(ctx context.Context) {
	var i ServerInfo
	err := db.conn.QueryRowContext(ctx, serverInfo[db.driver]).Scan(&i.Version, &i.Database, &i.User, &i.Server)
	if err != nil {
		slog.Warn("brak informacji o bazie danych", "err", err)
		return
	}
	db.info.Store(&i)
	slog.Info("informacje o bazie danych", "version", i.Version, "database", i.Database, "user", i.User, "server", i.Server)
}

// Info returns nil until the app has connected to the database.
func (db *DB) Info() *ServerInfo {
	if db == nil {
		return nil
	}
	return db.info.Load()
}

func dbAddr(driver string) string {
	defaultPort := "3306"
	if driver == "postgres" {
		defaultPort = "5432"
	}
	return net.JoinHostPort(config.Get("DB_HOST", ""), config.Get("DB_PORT", defaultPort))
}

func mysqlDSN() string {
	cfg := mysql.NewConfig()
	cfg.Net = "tcp"
	cfg.Addr = dbAddr("mysql")
	cfg.User = config.Get("DB_USER", "")
	cfg.Passwd = config.Get("DB_PASSWORD", "")
	cfg.DBName = config.Get("DB_NAME", "")
	return cfg.FormatDSN()
}

func postgresDSN() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(config.Get("DB_USER", ""), config.Get("DB_PASSWORD", "")),
		Host:     dbAddr("postgres"),
		Path:     config.Get("DB_NAME", ""),
		RawQuery: "sslmode=disable",
	}
	return u.String()
}

// Run returns the error itself only to the log, the page shows a generic message.
func (db *DB) Run(ctx context.Context, album string) (Result, error) {
	result := Result{Album: album, Source: "baza danych"}
	if db == nil {
		return result, ErrNotConfigured
	}
	number, _ := strconv.ParseInt(album, 10, 64)
	shift, divisor := number%10, number/10%1000+2
	rows, err := db.conn.QueryContext(ctx, db.query, shift, divisor)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var row Row
		if err := rows.Scan(&row.Group, &row.Count, &row.Average); err != nil {
			return result, err
		}
		result.Rows = append(result.Rows, row)
	}
	err = rows.Err()
	if err == nil && db.info.Load() == nil {
		db.loadInfo(ctx)
	}
	return result, err
}

// ValidAlbum accepts only digits, so the album number can be split into numbers for the query.
func ValidAlbum(album string) bool {
	if album == "" || len(album) > 10 {
		return false
	}
	for _, r := range album {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

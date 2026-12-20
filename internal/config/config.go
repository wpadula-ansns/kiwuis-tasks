// Package config reads the app settings from environment variables.
package config

import (
	"net"
	"net/url"
	"os"
	"strings"
)

// Get returns the trimmed value of key, or fallback when the variable is empty.
func Get(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func Port() string  { return Get("PORT", "8080") }
func Album() string { return Get("NUMER_ALBUMU", "") }

// Pod is the host name, which Kubernetes sets to the Pod name.
func Pod() string {
	name, err := os.Hostname()
	if err != nil {
		return "nieznany"
	}
	return name
}

// DBHost is empty when the database is not configured; the app then runs without saving posts.
func DBHost() string { return Get("DB_HOST", "") }

// DBAddr is host:port, used in logs and on the page.
func DBAddr() string { return net.JoinHostPort(DBHost(), Get("DB_PORT", "5432")) }

// DBURL builds the PostgreSQL connection string from DB_* variables.
func DBURL() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(Get("DB_USER", "studentownia"), Get("DB_PASSWORD", "")),
		Host:     DBAddr(),
		Path:     Get("DB_NAME", "studentownia"),
		RawQuery: "sslmode=disable&connect_timeout=2",
	}
	return u.String()
}

// HubAddr is the classroom server address from the board; empty means the app shows only local entries.
func HubAddr() string { return Get("ADRES_SERWERA_SALI", "") }

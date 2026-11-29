// Package config reads the app settings from environment variables.
package config

import (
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
func Date() string  { return Get("DATA_WYKONANIA", "") }

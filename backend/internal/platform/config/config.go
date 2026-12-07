// Package config reads all runtime settings from environment variables
// (12-factor style): the same binary runs locally, in CI and on Render,
// and only the environment changes.
package config

import (
	"errors"
	"strings"
)

type Config struct {
	Port        string // Render injects PORT; we must listen on it
	DatabaseURL string // Postgres connection string (contains a password — never log it)
	AppEnv      string // "development" or "production"
}

// Load builds a Config from getenv (os.Getenv in production; a fake in tests).
// Errors name the missing variables but never echo any values, because
// values like DATABASE_URL contain secrets.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Port:        withDefault(getenv("PORT"), "8080"),
		DatabaseURL: strings.TrimSpace(getenv("DATABASE_URL")),
		AppEnv:      withDefault(getenv("APP_ENV"), "development"),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("config: DATABASE_URL is required")
	}
	return cfg, nil
}

func withDefault(v, def string) string {
	if v = strings.TrimSpace(v); v != "" {
		return v
	}
	return def
}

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
	DatabaseURL string // Postgres connection string (contains a password, so never log it)
	AppEnv      string // "development" or "production"
	AppBaseURL  string // public URL used in email links, no trailing slash
	BrevoAPIKey string // secret
	MailFrom    string // verified Brevo sender address
}

func (c Config) IsProduction() bool { return c.AppEnv == "production" }

// Load builds a Config from getenv (os.Getenv in production; a fake in tests).
// Errors name the missing variables but never echo any values, because
// values like DATABASE_URL contain secrets.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Port:        withDefault(getenv("PORT"), "8080"),
		DatabaseURL: strings.TrimSpace(getenv("DATABASE_URL")),
		AppEnv:      withDefault(getenv("APP_ENV"), "development"),
		AppBaseURL:  strings.TrimRight(strings.TrimSpace(getenv("APP_BASE_URL")), "/"),
		BrevoAPIKey: strings.TrimSpace(getenv("BREVO_API_KEY")),
		MailFrom:    strings.TrimSpace(getenv("MAIL_FROM")),
	}

	var missing []string
	if cfg.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if cfg.IsProduction() {
		// Production must send real email to real links, so refuse to start
		// rather than silently falling back to the dev log mailer.
		for name, v := range map[string]string{"APP_BASE_URL": cfg.AppBaseURL, "BREVO_API_KEY": cfg.BrevoAPIKey, "MAIL_FROM": cfg.MailFrom} {
			if v == "" {
				missing = append(missing, name)
			}
		}
	} else if cfg.AppBaseURL == "" {
		cfg.AppBaseURL = "http://localhost:5173" // the Vite dev server
	}
	if len(missing) > 0 {
		return Config{}, errors.New("config: missing required environment variables: " + strings.Join(missing, ", "))
	}
	return cfg, nil
}

func withDefault(v, def string) string {
	if v = strings.TrimSpace(v); v != "" {
		return v
	}
	return def
}

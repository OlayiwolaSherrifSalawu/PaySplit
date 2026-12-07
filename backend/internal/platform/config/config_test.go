package config

import (
	"strings"
	"testing"
)

// env builds a fake os.Getenv from a map, so tests never touch the real environment.
func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "x"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("Port = %q, want 8080", cfg.Port)
	}
	if cfg.AppEnv != "development" {
		t.Errorf("AppEnv = %q, want development", cfg.AppEnv)
	}
}

func TestLoadPortFromEnv(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "x", "PORT": "10000"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != "10000" {
		t.Errorf("Port = %q, want 10000", cfg.Port)
	}
}

func TestLoadMissingDatabaseURL(t *testing.T) {
	const secretish = "super-secret-value"
	_, err := Load(env(map[string]string{"PORT": secretish, "APP_ENV": secretish}))
	if err == nil {
		t.Fatal("expected an error when DATABASE_URL is missing")
	}
	if !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Errorf("error %q should name DATABASE_URL", err)
	}
	if strings.Contains(err.Error(), secretish) {
		t.Errorf("error %q leaks an environment value", err)
	}
}

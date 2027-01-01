package config

import (
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"
)

// setEnv replaces every variable Load reads with only those given.
func setEnv(t *testing.T, vars map[string]string) {
	t.Helper()
	for _, key := range []string{"APP_ENV", "PORT", "LOG_LEVEL", "DATABASE_URL", "DB_MAX_CONNS", "CORS_ALLOWED_ORIGINS"} {
		t.Setenv(key, "") // records the old value for restoration
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	for key, value := range vars {
		t.Setenv(key, value)
	}
}

func TestLoadDefaults(t *testing.T) {
	setEnv(t, map[string]string{"DATABASE_URL": "postgres://localhost/zeke"})

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AppEnv != Development || cfg.Port != 8080 || cfg.LogLevel != slog.LevelInfo || cfg.DBMaxConns != 10 {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
	if len(cfg.CORSAllowedOrigins) != 0 {
		t.Errorf("CORS origins = %q, want none", cfg.CORSAllowedOrigins)
	}
}

func TestLoadValues(t *testing.T) {
	setEnv(t, map[string]string{
		"APP_ENV":              "production",
		"LOG_LEVEL":            "debug",
		"DATABASE_URL":         "postgres://localhost/zeke?sslmode=verify-full",
		"CORS_ALLOWED_ORIGINS": "http://localhost:3000,https://example.com",
	})

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("log level = %v", cfg.LogLevel)
	}
	if want := []string{"http://localhost:3000", "https://example.com"}; !slices.Equal(cfg.CORSAllowedOrigins, want) {
		t.Errorf("origins = %q, want %q", cfg.CORSAllowedOrigins, want)
	}
}

func TestLoadInvalid(t *testing.T) {
	tests := map[string]struct {
		key, value string
	}{
		"missing database URL":  {"DATABASE_URL", ""},
		"unknown environment":   {"APP_ENV", "staging"},
		"port out of range":     {"PORT", "70000"},
		"port not a number":     {"PORT", "http"},
		"unknown log level":     {"LOG_LEVEL", "loud"},
		"no connections":        {"DB_MAX_CONNS", "0"},
		"wildcard origin":       {"CORS_ALLOWED_ORIGINS", "*"},
		"wildcard subdomain":    {"CORS_ALLOWED_ORIGINS", "https://*.example.com"},
		"origin with path":      {"CORS_ALLOWED_ORIGINS", "https://example.com/"},
		"origin without scheme": {"CORS_ALLOWED_ORIGINS", "example.com"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			setEnv(t, map[string]string{"DATABASE_URL": "postgres://localhost/zeke"})
			t.Setenv(tt.key, tt.value)

			_, err := Load()
			if err == nil {
				t.Fatalf("Load accepted %s=%q", tt.key, tt.value)
			}
			t.Log(strings.TrimSpace(err.Error()))
		})
	}
}

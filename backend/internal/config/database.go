package config

import (
	"errors"
	"fmt"

	"github.com/caarlos0/env/v11"
	"github.com/jackc/pgx/v5"
)

// LoadDatabaseURL reads only the database settings, for commands that don't
// need the full Config.
func LoadDatabaseURL() (string, error) {
	cfg, err := env.ParseAs[struct {
		AppEnv      string `env:"APP_ENV" envDefault:"development"`
		DatabaseURL string `env:"DATABASE_URL,required,notEmpty"`
	}]()
	if err != nil {
		return "", fmt.Errorf("parse environment: %w", err)
	}
	if err := errors.Join(validateAppEnv(cfg.AppEnv), validateDatabaseURL(cfg.AppEnv, cfg.DatabaseURL)); err != nil {
		return "", fmt.Errorf("invalid configuration: %w", err)
	}
	return cfg.DatabaseURL, nil
}

// validateDatabaseURL rejects production URLs that can silently fall back to
// plaintext, which is pgx's default. An explicit sslmode=disable is allowed
// for private networks.
func validateDatabaseURL(appEnv, url string) error {
	if appEnv != Production {
		return nil
	}
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return fmt.Errorf("DATABASE_URL: %w", err)
	}
	for _, fallback := range cfg.Fallbacks {
		if (fallback.TLSConfig == nil) != (cfg.TLSConfig == nil) {
			return errors.New("DATABASE_URL must set sslmode to verify-full, verify-ca, require or disable in production")
		}
	}
	return nil
}

// Package config loads and validates runtime configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/caarlos0/env/v11"
)

// Accepted values of APP_ENV.
const (
	Development = "development"
	Production  = "production"
)

// Config is the API's runtime configuration.
type Config struct {
	AppEnv             string     `env:"APP_ENV" envDefault:"development"`
	Port               int        `env:"PORT" envDefault:"8080"`
	LogLevel           slog.Level `env:"LOG_LEVEL" envDefault:"info"`
	DatabaseURL        string     `env:"DATABASE_URL,required,notEmpty"`
	DBMaxConns         int32      `env:"DB_MAX_CONNS" envDefault:"10"`
	CORSAllowedOrigins []string   `env:"CORS_ALLOWED_ORIGINS" envSeparator:","`
}

// Load reads the configuration from the process environment.
func Load() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, fmt.Errorf("parse environment: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return cfg, nil
}

func (c Config) validate() error {
	errs := []error{validateAppEnv(c.AppEnv), validateDatabaseURL(c.AppEnv, c.DatabaseURL)}
	if c.Port < 1 || c.Port > 65535 {
		errs = append(errs, fmt.Errorf("PORT must be between 1 and 65535, got %d", c.Port))
	}
	if c.DBMaxConns < 1 {
		errs = append(errs, fmt.Errorf("DB_MAX_CONNS must be at least 1, got %d", c.DBMaxConns))
	}
	for _, origin := range c.CORSAllowedOrigins {
		if !validOrigin(origin) {
			errs = append(errs, fmt.Errorf("CORS_ALLOWED_ORIGINS: %q is not an origin such as https://example.com", origin))
		}
	}
	return errors.Join(errs...)
}

func validateAppEnv(appEnv string) error {
	if appEnv != Development && appEnv != Production {
		return fmt.Errorf("APP_ENV must be %q or %q, got %q", Development, Production, appEnv)
	}
	return nil
}

// validOrigin accepts only an exact scheme://host[:port]; wildcards are rejected.
func validOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	return origin == u.Scheme+"://"+u.Host && u.Hostname() != "" && !strings.Contains(u.Host, "*")
}

// Package config loads and validates runtime configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/netip"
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
	// WebURL is the web app's origin, used in emailed links and CSRF checks.
	WebURL       string `env:"WEB_URL" envDefault:"http://localhost:3000"`
	EmailFrom    string `env:"EMAIL_FROM" envDefault:"Zeke <no-reply@localhost>"`
	SMTPHost     string `env:"SMTP_HOST" envDefault:"localhost"`
	SMTPPort     int    `env:"SMTP_PORT" envDefault:"1026"`
	SMTPUsername string `env:"SMTP_USERNAME"`
	SMTPPassword string `env:"SMTP_PASSWORD"`
	// TrustedProxies are the ranges whose X-Forwarded-For is believed.
	TrustedProxies []string `env:"TRUSTED_PROXIES" envSeparator:","`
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
	for _, prefix := range c.TrustedProxies {
		if _, err := netip.ParsePrefix(prefix); err != nil {
			errs = append(errs, fmt.Errorf("TRUSTED_PROXIES: %q is not a range such as 10.0.0.0/8", prefix))
		}
	}
	errs = append(errs, c.validateEmail()...)
	return errors.Join(errs...)
}

func (c Config) validateEmail() []error {
	var errs []error
	if !validOrigin(c.WebURL) {
		errs = append(errs, fmt.Errorf("WEB_URL: %q is not an origin such as https://example.com", c.WebURL))
	}
	from, fromErr := mail.ParseAddress(c.EmailFrom)
	if fromErr != nil {
		errs = append(errs, fmt.Errorf("EMAIL_FROM: %q is not an email address", c.EmailFrom))
	}
	if c.SMTPPort < 1 || c.SMTPPort > 65535 {
		errs = append(errs, fmt.Errorf("SMTP_PORT must be between 1 and 65535, got %d", c.SMTPPort))
	}
	if (c.SMTPUsername == "") != (c.SMTPPassword == "") {
		errs = append(errs, errors.New("SMTP_USERNAME and SMTP_PASSWORD must be set together"))
	}
	if c.AppEnv != Production {
		return errs
	}
	if !strings.HasPrefix(c.WebURL, "https://") {
		errs = append(errs, errors.New("WEB_URL must use https in production"))
	}
	if fromErr == nil && strings.HasSuffix(from.Address, "@localhost") {
		errs = append(errs, errors.New("EMAIL_FROM must be set in production"))
	}
	// Credentials are also what make the sender insist on TLS.
	if c.SMTPUsername == "" {
		errs = append(errs, errors.New("SMTP_USERNAME and SMTP_PASSWORD are required in production"))
	}
	return errs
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

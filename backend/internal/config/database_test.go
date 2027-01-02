package config

import (
	"strings"
	"testing"
)

func TestDatabaseTLS(t *testing.T) {
	const base = "postgres://zeke:hunter2@db.example.com/zeke" //nolint:gosec // fake credentials
	tests := map[string]struct {
		appEnv, url string
		wantErr     bool
	}{
		"production default":     {Production, base, true},
		"production allow":       {Production, base + "?sslmode=allow", true},
		"production prefer":      {Production, base + "?sslmode=prefer", true},
		"production malformed":   {Production, base + "?sslmode=nope", true},
		"production require":     {Production, base + "?sslmode=require", false},
		"production verify-ca":   {Production, base + "?sslmode=verify-ca", false},
		"production verify-full": {Production, base + "?sslmode=verify-full", false},
		"production disable":     {Production, base + "?sslmode=disable", false},
		"production unix socket": {Production, "postgres:///zeke?host=/var/run/postgresql", false},
		"development default":    {Development, base, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			setEnv(t, map[string]string{
				"APP_ENV": tt.appEnv, "DATABASE_URL": tt.url,
				"WEB_URL": "https://zeke.example.com", "EMAIL_FROM": "no-reply@example.com",
				"SMTP_USERNAME": "resend", "SMTP_PASSWORD": "key",
			})

			_, loadErr := Load()
			_, urlErr := LoadDatabaseURL()

			for fn, err := range map[string]error{"Load": loadErr, "LoadDatabaseURL": urlErr} {
				if (err != nil) != tt.wantErr {
					t.Errorf("%s: err = %v, want error = %v", fn, err, tt.wantErr)
				}
				if err != nil && strings.Contains(err.Error(), "hunter2") {
					t.Errorf("%s leaked the password: %v", fn, err)
				}
			}
		})
	}
}

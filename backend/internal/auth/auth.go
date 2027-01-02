// Package auth manages artist accounts.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"zeke/backend/internal/database/sqlc"
)

// Options configures a Service.
type Options struct {
	Pool *pgxpool.Pool
	// WebURL is the origin of the web app, used in emailed links.
	WebURL string
	// Now defaults to the real clock.
	Now func() time.Time
}

// Service manages artist accounts.
type Service struct {
	q      *sqlc.Queries
	webURL string
	now    func() time.Time
}

// New returns a Service.
func New(opts Options) *Service {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Service{q: sqlc.New(opts.Pool), webURL: opts.WebURL, now: opts.Now}
}

// newToken returns a random secret and the hash under which it is stored.
func newToken() (token string, hash []byte) {
	token = rand.Text() + rand.Text()
	return token, hashToken(token)
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

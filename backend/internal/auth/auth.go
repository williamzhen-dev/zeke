// Package auth lets artists set a password, log in and stay logged in.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"zeke/backend/internal/database/sqlc"
	"zeke/backend/internal/httpx"
)

const hibpRangeURL = "https://api.pwnedpasswords.com/range/"

// Options configures a Service.
type Options struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	// WebURL is the origin of the web app, used in emailed links.
	WebURL     string
	Production bool
	// Now and BreachURL default to the real clock and Have I Been Pwned.
	Now       func() time.Time
	BreachURL string
}

// Service implements authentication for artists.
type Service struct {
	pool       *pgxpool.Pool
	q          *sqlc.Queries
	logger     *slog.Logger
	webURL     string
	production bool
	now        func() time.Time
	breaches   breachChecker
	hasher     *hasher
}

// New returns a Service.
func New(opts Options) *Service {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.BreachURL == "" {
		opts.BreachURL = hibpRangeURL
	}
	return &Service{
		pool:       opts.Pool,
		q:          sqlc.New(opts.Pool),
		logger:     opts.Logger,
		webURL:     opts.WebURL,
		production: opts.Production,
		now:        opts.Now,
		breaches:   breachChecker{url: opts.BreachURL, client: &http.Client{Timeout: breachTimeout}},
		hasher:     newHasher(),
	}
}

// Routes mounts the authentication endpoints under /auth.
func (s *Service) Routes(r chi.Router) {
	csrf := http.NewCrossOriginProtection()
	// WebURL is validated as an origin by config.Load.
	if err := csrf.AddTrustedOrigin(s.webURL); err != nil {
		panic(fmt.Sprintf("auth: web URL: %v", err))
	}
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "cross-origin request refused")
	}))

	r.Route("/auth", func(r chi.Router) {
		r.Use(csrf.Handler)
		r.Post("/login", httpx.Handler(s.logger, s.login))
		r.Post("/logout", httpx.Handler(s.logger, s.logout))
		r.Post("/password-reset", httpx.Handler(s.logger, s.requestReset))
		r.Post("/password", httpx.Handler(s.logger, s.setPassword))
		r.With(s.RequireArtist).Get("/me", httpx.Handler(s.logger, s.me))
	})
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

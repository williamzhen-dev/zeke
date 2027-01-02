package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"zeke/backend/internal/database/sqlc"
	"zeke/backend/internal/httpx"
)

const (
	sessionLifetime    = 30 * 24 * time.Hour
	sessionIdleTimeout = 7 * 24 * time.Hour
)

// Artist is the signed-in artist.
type Artist struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
}

type artistKey struct{}

// ArtistFrom returns the artist that RequireArtist put in ctx.
func ArtistFrom(ctx context.Context) (Artist, bool) {
	a, ok := ctx.Value(artistKey{}).(Artist)
	return a, ok
}

// RequireArtist rejects requests without a live session.
func (s *Service) RequireArtist(next http.Handler) http.Handler {
	return httpx.Handler(s.logger, func(w http.ResponseWriter, r *http.Request) error {
		unauthorized := httpx.NewError(http.StatusUnauthorized, "not logged in")
		cookie, err := r.Cookie(s.cookieName())
		if err != nil {
			return unauthorized
		}
		now := s.now()
		row, err := s.q.TouchSession(r.Context(), sqlc.TouchSessionParams{
			TokenHash: hashToken(cookie.Value), Now: now, IdleCutoff: now.Add(-sessionIdleTimeout),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return unauthorized
		}
		if err != nil {
			return fmt.Errorf("load session: %w", err)
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), artistKey{}, Artist(row))))
		return nil
	})
}

func (s *Service) cookieName() string {
	// The prefix makes browsers require Secure, Path=/ and no Domain.
	if s.production {
		return "__Host-session"
	}
	return "session"
}

// setSessionCookie stores the token in the browser; a negative maxAge removes it.
func (s *Service) setSessionCookie(w http.ResponseWriter, token string, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure is off only for plain-HTTP development
		Name:     s.cookieName(),
		Value:    token,
		Path:     "/",
		MaxAge:   int(maxAge.Seconds()),
		HttpOnly: true,
		Secure:   s.production,
		SameSite: http.SameSiteLaxMode,
	})
}

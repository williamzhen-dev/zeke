package auth

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"zeke/backend/internal/database"
	"zeke/backend/internal/database/sqlc"
	"zeke/backend/internal/httpx"
)

const maxEmailLen = 254

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func (s *Service) login(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return err
	}
	// Every failure looks the same, so as not to reveal which accounts exist.
	rejected := httpx.NewError(http.StatusUnauthorized, "invalid email or password")
	email := normalizeEmail(body.Email)
	if email == "" || len(email) > maxEmailLen || body.Password == "" || len(body.Password) > maxPasswordBytes {
		return rejected
	}

	ctx := r.Context()
	artist, err := s.q.GetArtistByEmail(ctx, email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("find artist: %w", err)
	}
	hash := s.hasher.dummy
	if artist.PasswordHash != nil {
		hash = *artist.PasswordHash
	}
	ok, err := s.hasher.verify(ctx, hash, body.Password)
	if err != nil {
		return fmt.Errorf("verify password: %w", err)
	}
	if !ok || artist.PasswordHash == nil {
		return rejected
	}

	token, tokenHash := newToken()
	now := s.now()
	created, err := s.q.CreateSession(ctx, sqlc.CreateSessionParams{
		TokenHash: tokenHash, ArtistID: artist.ID, PasswordHash: hash,
		Now: now, ExpiresAt: now.Add(sessionLifetime),
	})
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	if created == 0 {
		return rejected
	}
	s.setSessionCookie(w, token, sessionLifetime)
	return httpx.WriteJSON(w, http.StatusOK, Artist{ID: artist.ID, Name: artist.Name, Email: artist.Email})
}

func (s *Service) logout(w http.ResponseWriter, r *http.Request) error {
	if cookie, err := r.Cookie(s.cookieName()); err == nil {
		if err := s.q.DeleteSession(r.Context(), hashToken(cookie.Value)); err != nil {
			return fmt.Errorf("delete session: %w", err)
		}
	}
	s.setSessionCookie(w, "", -time.Second)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) me(w http.ResponseWriter, r *http.Request) error {
	artist, ok := ArtistFrom(r.Context())
	if !ok {
		return errors.New("me: mounted without RequireArtist")
	}
	return httpx.WriteJSON(w, http.StatusOK, artist)
}

func (s *Service) setPassword(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return err
	}
	ctx := r.Context()
	if err := s.checkNewPassword(ctx, body.Password); err != nil {
		return err
	}
	hash, err := s.hasher.hash(ctx, body.Password)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	err = database.InTx(ctx, s.pool, func(q *sqlc.Queries) error {
		now := s.now()
		id, err := q.ConsumePasswordToken(ctx, sqlc.ConsumePasswordTokenParams{
			TokenHash: hashToken(body.Token), Now: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusBadRequest, "this link is invalid or has expired")
		}
		if err != nil {
			return fmt.Errorf("use link: %w", err)
		}
		if err := q.SetArtistPassword(ctx, sqlc.SetArtistPasswordParams{ID: id, PasswordHash: hash}); err != nil {
			return fmt.Errorf("set password: %w", err)
		}
		if err := q.DeleteArtistPasswordTokens(ctx, id); err != nil {
			return fmt.Errorf("delete other links: %w", err)
		}
		if err := q.DeleteArtistSessions(ctx, id); err != nil {
			return fmt.Errorf("end sessions: %w", err)
		}
		return q.EnqueueEmail(ctx, sqlc.EnqueueEmailParams{Kind: kindPasswordChanged, ArtistID: id, Now: now})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

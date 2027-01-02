package auth

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"zeke/backend/internal/database/sqlc"
	"zeke/backend/internal/email"
)

const (
	kindPasswordSetup   = "password_setup"
	kindPasswordReset   = "password_reset"
	kindPasswordChanged = "password_changed"
)

const (
	setupLinkTTL = 7 * 24 * time.Hour
	resetLinkTTL = time.Hour
)

// ComposeEmail builds a queued email, creating its one-time link if it has one.
func (s *Service) ComposeEmail(ctx context.Context, kind string, artistID uuid.UUID) (email.Message, error) {
	artist, err := s.q.GetArtist(ctx, artistID)
	if err != nil {
		return email.Message{}, fmt.Errorf("find artist: %w", err)
	}
	var subject, body string
	switch kind {
	case kindPasswordSetup:
		link, err := s.newLink(ctx, artistID, setupLinkTTL)
		if err != nil {
			return email.Message{}, err
		}
		subject = "Set up your Zeke password"
		body = fmt.Sprintf("An account has been created for you. Set your password here:\n\n%s\n\n"+
			"The link works once and expires in 7 days. After that, request a new one at %s/forgot-password",
			link, s.webURL)
	case kindPasswordReset:
		link, err := s.newLink(ctx, artistID, resetLinkTTL)
		if err != nil {
			return email.Message{}, err
		}
		subject = "Reset your Zeke password"
		body = fmt.Sprintf("Set a new password here:\n\n%s\n\nThe link works once and expires in 1 hour. "+
			"If you didn't ask for this, you can ignore this email.", link)
	case kindPasswordChanged:
		subject = "Your Zeke password was changed"
		body = fmt.Sprintf("Your password was just changed. If this wasn't you, reset it now:\n\n%s/forgot-password",
			s.webURL)
	default:
		return email.Message{}, fmt.Errorf("unknown email kind %q", kind)
	}
	return email.Message{To: artist.Email, Subject: subject, Body: fmt.Sprintf("Hi %s,\n\n%s\n", artist.Name, body)}, nil
}

func (s *Service) newLink(ctx context.Context, artistID uuid.UUID, ttl time.Duration) (string, error) {
	token, hash := newToken()
	if err := s.q.CreatePasswordToken(ctx, sqlc.CreatePasswordTokenParams{
		TokenHash: hash, ArtistID: artistID, ExpiresAt: s.now().Add(ttl),
	}); err != nil {
		return "", fmt.Errorf("create link: %w", err)
	}
	// After #, the token is never sent to a server or in a Referer header.
	return s.webURL + "/set-password#token=" + token, nil
}

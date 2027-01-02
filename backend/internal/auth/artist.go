package auth

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"zeke/backend/internal/database"
	"zeke/backend/internal/database/sqlc"
)

const (
	maxNameRunes    = 100
	uniqueViolation = "23505"
)

// CreateArtist adds an artist and queues the email inviting them to set a
// password.
func CreateArtist(ctx context.Context, pool *pgxpool.Pool, name, address string, now time.Time) (Artist, error) {
	name, address = strings.TrimSpace(name), normalizeEmail(address)
	if name == "" || utf8.RuneCountInString(name) > maxNameRunes {
		return Artist{}, fmt.Errorf("name must be 1 to %d characters", maxNameRunes)
	}
	if parsed, err := mail.ParseAddress(address); err != nil || parsed.Address != address || len(address) > maxEmailLen {
		return Artist{}, errors.New("email is not a valid address")
	}

	var created Artist
	err := database.InTx(ctx, pool, func(q *sqlc.Queries) error {
		row, err := q.CreateArtist(ctx, sqlc.CreateArtistParams{Name: name, Email: address})
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == uniqueViolation {
			return errors.New("an artist with that email already exists")
		}
		if err != nil {
			return fmt.Errorf("create artist: %w", err)
		}
		created = Artist{ID: row.ID, Name: row.Name, Email: row.Email}
		return q.EnqueueEmail(ctx, sqlc.EnqueueEmailParams{Kind: kindPasswordSetup, ArtistID: row.ID, Now: now})
	})
	return created, err
}

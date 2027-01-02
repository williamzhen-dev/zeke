package email

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/wneessen/go-mail"

	"zeke/backend/internal/database/sqlc"
)

const (
	pollInterval = 2 * time.Second
	sendTimeout  = 20 * time.Second
	// lease must exceed sendTimeout, or a slow send is picked up twice.
	lease       = 2 * time.Minute
	maxAttempts = 8
	maxBackoff  = time.Hour
)

var errCompose = errors.New("compose")

// Outbox is the queue of emails waiting to be sent.
type Outbox interface {
	ClaimEmail(ctx context.Context, arg sqlc.ClaimEmailParams) (sqlc.ClaimEmailRow, error)
	MarkEmailSent(ctx context.Context, arg sqlc.MarkEmailSentParams) error
	MarkEmailFailed(ctx context.Context, arg sqlc.MarkEmailFailedParams) error
	RetryEmail(ctx context.Context, arg sqlc.RetryEmailParams) error
}

// Sender delivers a message.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Composer builds the message for a queued email at the moment it is sent, so
// that secrets such as login links are never stored in the queue.
type Composer func(ctx context.Context, kind string, artistID uuid.UUID) (Message, error)

// Worker sends queued emails, retrying failures.
type Worker struct {
	Outbox  Outbox
	Compose Composer
	Sender  Sender
	Logger  *slog.Logger
	Now     func() time.Time
}

// Run sends queued emails until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		for ctx.Err() == nil {
			found, err := w.ProcessNext(ctx)
			if err != nil {
				w.Logger.ErrorContext(ctx, "email queue failed", "error", err)
			}
			if !found || err != nil {
				break
			}
		}
	}
}

// ProcessNext sends one due email and reports whether there was one. A failed
// send is scheduled for retry and is not an error.
func (w *Worker) ProcessNext(ctx context.Context) (bool, error) {
	now := w.Now()
	job, err := w.Outbox.ClaimEmail(ctx, sqlc.ClaimEmailParams{Now: now, LeaseUntil: now.Add(lease)})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("claim email: %w", err)
	}

	// Shutdown must not interrupt a send and leave it unrecorded.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout)
	defer cancel()
	sendErr := w.send(ctx, job)
	ctx, cancelRecord := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout)
	defer cancelRecord()

	attrs := []any{"email_id", job.ID, "artist_id", job.ArtistID, "attempt", job.Attempts}
	switch {
	case sendErr == nil:
		err = w.Outbox.MarkEmailSent(ctx, sqlc.MarkEmailSentParams{ID: job.ID, Now: w.Now()})
	case job.Attempts >= maxAttempts:
		w.Logger.ErrorContext(ctx, "email abandoned", append(attrs, "reason", reason(sendErr))...)
		err = w.Outbox.MarkEmailFailed(ctx, sqlc.MarkEmailFailedParams{ID: job.ID, Now: w.Now()})
	default:
		w.Logger.WarnContext(ctx, "email failed, will retry", append(attrs, "reason", reason(sendErr))...)
		backoff := min(time.Minute<<(job.Attempts-1), maxBackoff)
		err = w.Outbox.RetryEmail(ctx, sqlc.RetryEmailParams{ID: job.ID, NextAttemptAt: w.Now().Add(backoff)})
	}
	if err != nil {
		return true, fmt.Errorf("record result of email %d: %w", job.ID, err)
	}
	return true, nil
}

func (w *Worker) send(ctx context.Context, job sqlc.ClaimEmailRow) error {
	m, err := w.Compose(ctx, job.Kind, job.ArtistID)
	if err != nil {
		return fmt.Errorf("%w: %w", errCompose, err)
	}
	return w.Sender.Send(ctx, m)
}

// reason describes a failure without the error text of a mail server, which
// can quote the recipient's address.
func reason(err error) string {
	if errors.Is(err, errCompose) {
		return err.Error()
	}
	if sendErr, ok := errors.AsType[*mail.SendError](err); ok {
		return fmt.Sprintf("SMTP %d %s", sendErr.ErrorCode(), sendErr.EnhancedStatusCode())
	}
	if netErr, ok := errors.AsType[*net.OpError](err); ok {
		return netErr.Error()
	}
	return fmt.Sprintf("%T", errors.Unwrap(err))
}

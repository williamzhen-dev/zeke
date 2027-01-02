package auth_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"zeke/backend/internal/auth"
	"zeke/backend/internal/database/sqlc"
	"zeke/backend/internal/email"
)

const (
	webURL  = "https://zeke.example.com"
	address = "ann@example.com"
)

var linkToken = regexp.MustCompile(`#token=(\w+)`)

// syncBuffer lets concurrent requests write logs.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type outbox struct {
	mu   sync.Mutex
	sent []email.Message
	fail bool
}

func (o *outbox) Send(_ context.Context, m email.Message) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.fail {
		return errors.New("550 rejected " + m.To)
	}
	o.sent = append(o.sent, m)
	return nil
}

type harness struct {
	t       *testing.T
	pool    *pgxpool.Pool
	service *auth.Service
	worker  *email.Worker
	mail    *outbox
	logs    *syncBuffer
	skew    atomic.Int64
}

func newHarness(t *testing.T, pool *pgxpool.Pool) *harness {
	t.Helper()
	if _, err := pool.Exec(t.Context(), "TRUNCATE artists CASCADE"); err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, pool: pool, mail: &outbox{}, logs: &syncBuffer{}}

	logger := slog.New(slog.NewJSONHandler(h.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	h.service = auth.New(auth.Options{Pool: pool, WebURL: webURL, Now: h.now})
	h.worker = &email.Worker{
		Outbox: sqlc.New(pool), Compose: h.service.ComposeEmail, Sender: h.mail, Logger: logger, Now: h.now,
	}
	return h
}

func (h *harness) now() time.Time { return time.Now().Add(time.Duration(h.skew.Load())) }

func (h *harness) advance(d time.Duration) { h.skew.Add(int64(d)) }

func (h *harness) createArtist(email string) auth.Artist {
	h.t.Helper()
	artist, err := auth.CreateArtist(h.t.Context(), h.pool, "Ann", email, h.now())
	if err != nil {
		h.t.Fatal(err)
	}
	return artist
}

// deliver sends every due email and returns those sent by this call.
func (h *harness) deliver() []email.Message {
	h.t.Helper()
	before := len(h.mail.sent)
	for {
		found, err := h.worker.ProcessNext(h.t.Context())
		if err != nil {
			h.t.Fatal(err)
		}
		if !found {
			return h.mail.sent[before:]
		}
	}
}

// deliveredToken sends the one due email and returns the token in its link.
func (h *harness) deliveredToken() string {
	h.t.Helper()
	sent := h.deliver()
	if len(sent) != 1 {
		h.t.Fatalf("sent %d emails, want 1", len(sent))
	}
	match := linkToken.FindStringSubmatch(sent[0].Body)
	if match == nil || !strings.Contains(sent[0].Body, webURL+"/set-password#token=") {
		h.t.Fatalf("no link in %q", sent[0].Body)
	}
	return match[1]
}

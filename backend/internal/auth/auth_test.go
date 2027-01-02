package auth_test

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"zeke/backend/internal/auth"
	"zeke/backend/internal/database"
	"zeke/backend/internal/database/dbtest"
	"zeke/backend/internal/database/sqlc"
	"zeke/backend/internal/email"
)

func TestAuth(t *testing.T) {
	url := dbtest.Start(t)
	dbtest.Migrate(t, url)
	pool, err := database.NewPool(t.Context(), url, 8)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	tests := map[string]func(*testing.T, *pgxpool.Pool){
		"invite":                      testInvite,
		"email retries then gives up": testEmailRetries,
		"workers share the queue":     testConcurrentWorkers,
		"logs hold no secrets":        testLogsHoldNoSecrets,
		"invalid artists":             testCreateArtist,
	}
	// Subtests share one database, so they run one at a time.
	for name, test := range tests {
		t.Run(name, func(t *testing.T) { test(t, pool) })
	}
}

func testInvite(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool)
	h.createArtist("  Ann@Example.com ")

	h.deliveredToken()

	if to := h.mail.sent[0].To; to != address {
		t.Errorf("invite went to %q", to)
	}
	if again := h.deliver(); len(again) != 0 {
		t.Errorf("sent again: %v", again)
	}
}

func testEmailRetries(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool)
	h.createArtist(address)
	h.mail.fail = true
	h.deliver()
	if sent := h.deliver(); len(sent) != 0 {
		t.Fatalf("retried at once: %v", sent)
	}
	h.mail.fail = false
	h.advance(2 * time.Minute)
	if sent := h.deliver(); len(sent) != 1 {
		t.Fatalf("sent %d after retry delay, want 1", len(sent))
	}

	h.createArtist("bo@example.com")
	h.mail.fail = true
	for range 8 {
		h.deliver()
		h.advance(2 * time.Hour)
	}
	h.mail.fail = false
	if sent := h.deliver(); len(sent) != 0 {
		t.Errorf("abandoned email was sent: %v", sent)
	}
	if !strings.Contains(h.logs.String(), "email abandoned") {
		t.Error("giving up was not logged")
	}
}

func testConcurrentWorkers(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool)
	var want []string
	for i := range 10 {
		want = append(want, fmt.Sprintf("n%d@example.com", i))
		h.createArtist(want[i])
	}

	var wg sync.WaitGroup
	for range 4 {
		worker := &email.Worker{
			Outbox: sqlc.New(pool), Compose: h.service.ComposeEmail, Sender: h.mail, Logger: h.worker.Logger, Now: h.now,
		}
		wg.Go(func() {
			for {
				found, err := worker.ProcessNext(t.Context())
				if err != nil {
					t.Error(err)
				}
				if !found || err != nil {
					return
				}
			}
		})
	}
	wg.Wait()

	var got []string
	for _, m := range h.mail.sent {
		got = append(got, m.To)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("sent to %q, want each once", got)
	}
}

func testLogsHoldNoSecrets(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool)
	h.createArtist(address)
	h.mail.fail = true
	h.deliver()
	h.mail.fail = false
	h.advance(2 * time.Minute)
	token := h.deliveredToken()

	logs := h.logs.String()
	if !strings.Contains(logs, "email failed") {
		t.Fatalf("expected events are missing: %s", logs)
	}
	for _, secret := range []string{address, token} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs contain %q", secret)
		}
	}
}

func testCreateArtist(t *testing.T, pool *pgxpool.Pool) {
	h := newHarness(t, pool)
	h.createArtist(address)
	tests := map[string]struct{ name, email string }{
		"duplicate":    {"Ann", "ANN@example.com"},
		"no name":      {"  ", "b@example.com"},
		"long name":    {strings.Repeat("a", 101), "b@example.com"},
		"not an email": {"Bo", "bo"},
		"display name": {"Bo", "Bo <b@example.com>"},
	}
	for name, tt := range tests {
		if _, err := auth.CreateArtist(t.Context(), pool, tt.name, tt.email, h.now()); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if sent := h.deliver(); len(sent) != 1 {
		t.Errorf("rejected artists queued email: %d sent", len(sent))
	}
}

package auth_test

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // mimics the leak-check service
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"zeke/backend/internal/auth"
	"zeke/backend/internal/config"
	"zeke/backend/internal/database/sqlc"
	"zeke/backend/internal/email"
	"zeke/backend/internal/server"
)

const (
	webURL     = "https://zeke.example.com"
	proxyAddr  = "10.0.0.1:5000"
	address    = "ann@example.com"
	passphrase = "correct horse battery staple"
	leaked     = "password-password-password"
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
	t         *testing.T
	pool      *pgxpool.Pool
	service   *auth.Service
	router    http.Handler
	worker    *email.Worker
	mail      *outbox
	logs      *syncBuffer
	skew      atomic.Int64
	leakCheck atomic.Bool
}

func newHarness(t *testing.T, pool *pgxpool.Pool, production bool) *harness {
	t.Helper()
	if _, err := pool.Exec(t.Context(), "TRUNCATE artists, rate_limits CASCADE"); err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, pool: pool, mail: &outbox{}, logs: &syncBuffer{}}
	h.leakCheck.Store(true)

	sum := sha1.Sum([]byte(leaked)) //nolint:gosec // see import
	digest := strings.ToUpper(hex.EncodeToString(sum[:]))
	breaches := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.leakCheck.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if r.URL.Path == "/"+digest[:5] {
			_, _ = fmt.Fprintf(w, "0000000000000000000000000000000000A:0\r\n%s:42\r\n", digest[5:])
		}
	}))
	t.Cleanup(breaches.Close)

	logger := slog.New(slog.NewJSONHandler(h.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	h.service = auth.New(auth.Options{
		Pool: pool, Logger: logger, WebURL: webURL, Production: production,
		Now: h.now, BreachURL: breaches.URL + "/",
	})
	h.router = server.NewRouter(config.Config{TrustedProxies: []string{"10.0.0.1/32"}},
		logger, sqlc.New(pool), h.service.Routes)
	h.worker = &email.Worker{
		Outbox: sqlc.New(pool), Compose: h.service.ComposeEmail, Sender: h.mail, Logger: logger, Now: h.now,
	}
	return h
}

func (h *harness) now() time.Time { return time.Now().Add(time.Duration(h.skew.Load())) }

func (h *harness) advance(d time.Duration) { h.skew.Add(int64(d)) }

type request struct {
	method, path, body string
	cookie             *http.Cookie
	// ip is the caller as reported by the trusted proxy.
	ip      string
	peer    string
	headers map[string]string
}

func (h *harness) do(req request) *httptest.ResponseRecorder {
	h.t.Helper()
	if req.method == "" {
		req.method = http.MethodPost
	}
	var body io.Reader
	if req.body != "" {
		body = strings.NewReader(req.body)
	}
	r := httptest.NewRequestWithContext(context.Background(), req.method, "/api/v1/auth/"+req.path, body)
	r.Header.Set("Content-Type", "application/json")
	r.RemoteAddr = proxyAddr
	if req.peer != "" {
		r.RemoteAddr = req.peer
	}
	if req.ip != "" {
		r.Header.Set("X-Forwarded-For", req.ip)
	}
	for key, value := range req.headers {
		r.Header.Set(key, value)
	}
	if req.cookie != nil {
		r.AddCookie(req.cookie)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, r)
	return rec
}

func (h *harness) login(email, password, ip string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(request{path: "login", ip: ip, body: fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)})
}

func (h *harness) reset(email, ip string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(request{path: "password-reset", ip: ip, body: fmt.Sprintf(`{"email":%q}`, email)})
}

func (h *harness) setPassword(token, password string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.do(request{path: "password", body: fmt.Sprintf(`{"token":%q,"password":%q}`, token, password)})
}

func (h *harness) me(cookie *http.Cookie) int {
	h.t.Helper()
	return h.do(request{method: http.MethodGet, path: "me", cookie: cookie}).Code
}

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

// activeArtist creates the artist at address, who has set the passphrase.
func (h *harness) activeArtist() {
	h.t.Helper()
	h.createArtist(address)
	h.expect(h.setPassword(h.deliveredToken(), passphrase), http.StatusNoContent)
	h.deliver()
}

func (h *harness) session() *http.Cookie {
	h.t.Helper()
	rec := h.login(address, passphrase, "192.0.2.1")
	h.expect(rec, http.StatusOK)
	return rec.Result().Cookies()[0]
}

func (h *harness) expect(rec *httptest.ResponseRecorder, status int) {
	h.t.Helper()
	if rec.Code != status {
		h.t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body)
	}
}

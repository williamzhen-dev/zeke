package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"zeke/backend/internal/config"
	"zeke/backend/internal/httpx"
)

type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) (int32, error) { return 1, f.err }

const origin = "http://localhost:3000"

func request(h http.Handler, method, path string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(context.Background(), method, path, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func router(db Pinger, origins ...string) http.Handler {
	return NewRouter(config.Config{CORSAllowedOrigins: origins}, slog.New(slog.DiscardHandler), db)
}

func TestRoutes(t *testing.T) {
	down := fakePinger{err: errors.New("connection refused")}
	tests := map[string]struct {
		db           Pinger
		method, path string
		wantStatus   int
	}{
		"alive":                {down, http.MethodGet, "/healthz", http.StatusOK},
		"ready":                {fakePinger{}, http.MethodGet, "/readyz", http.StatusOK},
		"not ready":            {down, http.MethodGet, "/readyz", http.StatusServiceUnavailable},
		"alive by HEAD":        {down, http.MethodHead, "/healthz", http.StatusOK},
		"unknown path by HEAD": {fakePinger{}, http.MethodHead, "/nope", http.StatusNotFound},
		"unknown path":         {fakePinger{}, http.MethodGet, "/nope", http.StatusNotFound},
		"unknown API path":     {fakePinger{}, http.MethodGet, "/api/v1/nope", http.StatusNotFound},
		"method not permitted": {fakePinger{}, http.MethodPost, "/healthz", http.StatusMethodNotAllowed},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			rec := request(router(tt.db), tt.method, tt.path)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.wantStatus, rec.Body)
			}
			want := "application/json"
			if tt.wantStatus >= 400 {
				want = "application/problem+json"
			}
			if got := rec.Header().Get("Content-Type"); got != want {
				t.Errorf("Content-Type = %q, want %q", got, want)
			}
			if rec.Header().Get("X-Request-Id") == "" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("missing standard headers: %v", rec.Header())
			}
			if strings.Contains(rec.Body.String(), "connection refused") {
				t.Errorf("internal error leaked: %s", rec.Body)
			}
		})
	}
}

func TestMethodNotAllowedSetsAllow(t *testing.T) {
	rec := request(router(fakePinger{}), http.MethodDelete, "/healthz")
	if got := rec.Header().Values("Allow"); !slices.Equal(got, []string{http.MethodGet, http.MethodHead}) {
		t.Errorf("Allow = %q, want GET and HEAD", got)
	}
}

func TestCORS(t *testing.T) {
	tests := map[string]struct {
		configured []string
		origin     string
		want       string
	}{
		"allowed":         {[]string{origin}, origin, origin},
		"other origin":    {[]string{origin}, "https://evil.example", ""},
		"none configured": {nil, origin, ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			rec := request(router(fakePinger{}, tt.configured...), http.MethodOptions, "/healthz",
				"Origin", tt.origin, "Access-Control-Request-Method", http.MethodGet)

			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tt.want {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPanicIsRecoveredAndLogged(t *testing.T) {
	var logs bytes.Buffer
	r := NewRouter(config.Config{}, slog.New(slog.NewJSONHandler(&logs, nil)), fakePinger{})
	r.Get("/boom/{id}", func(http.ResponseWriter, *http.Request) { panic("kaboom") })

	rec := request(r, http.MethodGet, "/boom/secret-token?key=hunter2")

	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "kaboom") {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	out := logs.String()
	for _, want := range []string{"kaboom", `"route":"/boom/{id}"`, `"status":500`} {
		if !strings.Contains(out, want) {
			t.Errorf("log is missing %s: %s", want, out)
		}
	}
	for _, secret := range []string{"secret-token", "hunter2"} {
		if strings.Contains(out, secret) {
			t.Errorf("log contains %q: %s", secret, out)
		}
	}
}

func TestPanicMidResponseAbortsConnection(t *testing.T) {
	var logs bytes.Buffer
	r := NewRouter(config.Config{}, slog.New(slog.NewJSONHandler(&logs, nil)), fakePinger{})
	r.Get("/partial", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("row\n", 2000))
		panic("kaboom")
	})
	ts := httptest.NewServer(r)
	defer ts.Close()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, ts.URL+"/partial", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if _, err := io.ReadAll(res.Body); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("read error = %v, want unexpected EOF", err)
	}

	ts.Close()
	for _, want := range []string{"kaboom", `"msg":"request"`, `"route":"/partial"`, `"aborted":true`} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log is missing %s: %s", want, logs.String())
		}
	}
}

// chi's Timeout also writes a status once the handler returns; it must not
// disturb the problem response the handler adapter has already sent.
func TestTimeoutReturnsProblem(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	r := chi.NewRouter()
	r.Use(logRequests(logger), middleware.Timeout(time.Millisecond))
	r.Get("/slow", httpx.Handler(logger, func(_ http.ResponseWriter, r *http.Request) error {
		<-r.Context().Done()
		return r.Context().Err()
	}))

	rec := request(r, http.MethodGet, "/slow")

	if rec.Code != http.StatusGatewayTimeout || !strings.Contains(rec.Body.String(), "request timed out") {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestShutdownOutlastsRequests(t *testing.T) {
	if shutdownTimeout <= requestTimeout {
		t.Errorf("shutdownTimeout %v must exceed requestTimeout %v", shutdownTimeout, requestTimeout)
	}
}

func TestRunShutsDownCleanly(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	srv := New(config.Config{}, logger, fakePinger{})
	srv.Addr = "127.0.0.1:0"
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := Run(ctx, logger, srv); err != nil {
		t.Fatal(err)
	}
}

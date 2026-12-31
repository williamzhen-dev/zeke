package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSON(t *testing.T) {
	tests := map[string]struct {
		contentType string
		body        string
		wantStatus  int // 0 means success
	}{
		"valid":            {"application/json; charset=utf-8", `{"name":"a"}`, 0},
		"wrong media type": {"text/plain", `{"name":"a"}`, http.StatusUnsupportedMediaType},
		"empty":            {"application/json", ``, http.StatusBadRequest},
		"malformed":        {"application/json", `{"name":`, http.StatusBadRequest},
		"wrong type":       {"application/json", `{"name":1}`, http.StatusBadRequest},
		"unknown field":    {"application/json", `{"nope":1}`, http.StatusBadRequest},
		"two values":       {"application/json", `{}{}`, http.StatusBadRequest},
		"trailing garbage": {"application/json", `{} x`, http.StatusBadRequest},
		"too large":        {"application/json", `{"name":"` + strings.Repeat("a", MaxBodyBytes) + `"}`, http.StatusRequestEntityTooLarge},
		"large trailer":    {"application/json", `{}` + strings.Repeat(" ", MaxBodyBytes), http.StatusRequestEntityTooLarge},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(tt.body))
			r.Header.Set("Content-Type", tt.contentType)
			var dst struct {
				Name string `json:"name"`
			}

			err := DecodeJSON(httptest.NewRecorder(), r, &dst)

			if tt.wantStatus == 0 {
				if err != nil || dst.Name != "a" {
					t.Fatalf("err = %v, name = %q", err, dst.Name)
				}
				return
			}
			var httpErr *Error
			if !errors.As(err, &httpErr) || httpErr.Status != tt.wantStatus {
				t.Fatalf("err = %v, want status %d", err, tt.wantStatus)
			}
		})
	}
}

func TestHandlerErrors(t *testing.T) {
	tests := map[string]struct {
		err        error
		wantStatus int
		wantDetail string
	}{
		"client error": {NewError(http.StatusConflict, "slot taken"), http.StatusConflict, "slot taken"},
		"wrapped":      {fmt.Errorf("book: %w", NewError(http.StatusNotFound, "no slot")), http.StatusNotFound, "no slot"},
		"deadline":     {fmt.Errorf("query: %w", context.DeadlineExceeded), http.StatusGatewayTimeout, "request timed out"},
		"unknown":      {errors.New("password=hunter2"), http.StatusInternalServerError, ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			h := Handler(slog.New(slog.DiscardHandler), func(http.ResponseWriter, *http.Request) error {
				return tt.err
			})
			rec := httptest.NewRecorder()

			h(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

			var p Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if rec.Code != tt.wantStatus || p.Status != tt.wantStatus || p.Detail != tt.wantDetail {
				t.Errorf("got %d %+v, want %d %q", rec.Code, p, tt.wantStatus, tt.wantDetail)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
				t.Errorf("Content-Type = %q", got)
			}
		})
	}
}

func TestRequestID(t *testing.T) {
	tests := map[string]struct {
		sent string
		kept bool
	}{
		"none":         {"", false},
		"well formed":  {"abc-123_x.y", true},
		"unsafe chars": {"a b\"c", false},
		"too long":     {strings.Repeat("a", maxRequestIDLen+1), false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var inContext string
			h := RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				inContext = RequestIDFrom(r.Context())
			}))
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			r.Header.Set(RequestIDHeader, tt.sent)
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, r)

			got := rec.Header().Get(RequestIDHeader)
			if got == "" || got != inContext {
				t.Fatalf("header %q, context %q", got, inContext)
			}
			if (got == tt.sent) != tt.kept {
				t.Errorf("sent %q, got %q, want kept=%v", tt.sent, got, tt.kept)
			}
		})
	}
}

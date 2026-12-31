package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"zeke/backend/internal/httpx"
)

const readyTimeout = 2 * time.Second

// Pinger reports whether the database can serve queries.
type Pinger interface {
	Ping(ctx context.Context) (int32, error)
}

type status struct {
	Status string `json:"status"`
}

// healthz reports that the process is alive.
func healthz(logger *slog.Logger) http.HandlerFunc {
	return httpx.Handler(logger, func(w http.ResponseWriter, _ *http.Request) error {
		return httpx.WriteJSON(w, http.StatusOK, status{Status: "ok"})
	})
}

// readyz reports whether the process can take traffic.
func readyz(logger *slog.Logger, db Pinger) http.HandlerFunc {
	return httpx.Handler(logger, func(w http.ResponseWriter, r *http.Request) error {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()
		if _, err := db.Ping(ctx); err != nil {
			return &httpx.Error{Status: http.StatusServiceUnavailable, Detail: "database unavailable", Err: err}
		}
		return httpx.WriteJSON(w, http.StatusOK, status{Status: "ok"})
	})
}

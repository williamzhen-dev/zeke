package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"zeke/backend/internal/config"
	"zeke/backend/internal/httpx"
)

// NewRouter builds the API's handler tree, with features mounted under /api/v1.
func NewRouter(cfg config.Config, logger *slog.Logger, db Pinger, features ...func(chi.Router)) *chi.Mux {
	r := chi.NewRouter()

	// The connection's address, unless a trusted proxy reports the caller's.
	r.Use(middleware.ClientIPFromRemoteAddr)
	if len(cfg.TrustedProxies) > 0 {
		r.Use(middleware.ClientIPFromXFF(cfg.TrustedProxies...))
	}
	r.Use(
		httpx.RequestID,
		logRequests(logger),
		recoverPanics(logger),
		securityHeaders(cfg.AppEnv == config.Production),
	)
	// go-chi/cors allows every origin when the list is empty.
	if len(cfg.CORSAllowedOrigins) > 0 {
		r.Use(cors.Handler(cors.Options{
			AllowedOrigins: cfg.CORSAllowedOrigins,
			AllowedMethods: []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete},
			AllowedHeaders: []string{"Accept", "Authorization", "Content-Type", httpx.RequestIDHeader},
			ExposedHeaders: []string{httpx.RequestIDHeader},
			MaxAge:         int((10 * time.Minute).Seconds()),
		}))
	}
	r.Use(
		// Handlers must pass the request context on to database and network
		// calls for the timeout to take effect.
		middleware.Timeout(requestTimeout),
		middleware.GetHead,
	)

	// Set before mounting sub-routers so they inherit these.
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		httpx.WriteProblem(w, req, http.StatusNotFound, "")
	})
	r.MethodNotAllowed(methodNotAllowed(r))

	r.Get("/healthz", healthz(logger))
	r.Get("/readyz", readyz(logger, db))

	r.Route("/api/v1", func(api chi.Router) {
		for _, mount := range features {
			mount(api)
		}
	})

	return r
}

// methodNotAllowed restores the Allow header, which chi omits for custom
// 405 handlers.
func methodNotAllowed(routes chi.Routes) http.HandlerFunc {
	methods := []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}
	return func(w http.ResponseWriter, r *http.Request) {
		for _, m := range methods {
			if routes.Match(chi.NewRouteContext(), m, r.URL.Path) {
				w.Header().Add("Allow", m)
				if m == http.MethodGet { // served by middleware.GetHead
					w.Header().Add("Allow", http.MethodHead)
				}
			}
		}
		httpx.WriteProblem(w, r, http.StatusMethodNotAllowed, "")
	}
}

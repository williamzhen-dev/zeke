package database_test

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"zeke/backend/internal/config"
	"zeke/backend/internal/database"
	"zeke/backend/internal/database/sqlc"
	"zeke/backend/internal/server"
)

func TestPostgres(t *testing.T) {
	if testing.Short() {
		t.Skip("needs Docker")
	}
	ctx := context.Background()

	container, err := postgres.Run(ctx, "postgres:18", postgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	url, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("migrations are reversible", func(t *testing.T) {
		db, err := sql.Open("pgx", url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		m, err := database.NewMigrator(db)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := m.Up(ctx); err != nil {
			t.Fatalf("up: %v", err)
		}
		if _, err := m.DownTo(ctx, 0); err != nil {
			t.Fatalf("down: %v", err)
		}
		if _, err := m.Up(ctx); err != nil {
			t.Fatalf("up again: %v", err)
		}
	})

	t.Run("readiness", func(t *testing.T) {
		pool, err := database.NewPool(ctx, url, 2)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		h := server.NewRouter(config.Config{}, slog.New(slog.DiscardHandler), sqlc.New(pool))
		rec := httptest.NewRecorder()

		h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/readyz", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body)
		}
	})
}

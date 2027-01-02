// Command api runs the HTTP API.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"zeke/backend/internal/auth"
	"zeke/backend/internal/config"
	"zeke/backend/internal/database"
	"zeke/backend/internal/database/sqlc"
	"zeke/backend/internal/email"
	"zeke/backend/internal/server"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := newLogger(os.Stdout, cfg)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.NewPool(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	sender, err := email.NewSMTP(email.SMTPConfig{
		Host: cfg.SMTPHost, Port: cfg.SMTPPort,
		Username: cfg.SMTPUsername, Password: cfg.SMTPPassword, From: cfg.EmailFrom,
	})
	if err != nil {
		return err
	}
	queries := sqlc.New(pool)
	accounts := auth.New(auth.Options{
		Pool: pool, Logger: logger, WebURL: cfg.WebURL, Production: cfg.AppEnv == config.Production,
	})
	worker := &email.Worker{
		Outbox: queries, Compose: accounts.ComposeEmail, Sender: sender, Logger: logger, Now: time.Now,
	}

	// Background work stops, and is waited for, before the pool closes.
	ctx, cancel := context.WithCancel(ctx)
	var background sync.WaitGroup
	defer background.Wait()
	defer cancel()
	background.Go(func() { worker.Run(ctx) })
	background.Go(func() { accounts.RunCleanup(ctx) })

	return server.Run(ctx, logger, server.New(cfg, logger, queries, accounts.Routes))
}

func newLogger(w io.Writer, cfg config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	if cfg.AppEnv == config.Production {
		return slog.New(slog.NewJSONHandler(w, opts))
	}
	return slog.New(slog.NewTextHandler(w, opts))
}

// Command artist manages artist accounts.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"zeke/backend/internal/auth"
	"zeke/backend/internal/config"
	"zeke/backend/internal/database"
)

const usage = `usage: artist create "<name>" <email>`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "artist:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 3 || args[0] != "create" {
		return errors.New(usage)
	}
	url, err := config.LoadDatabaseURL()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.NewPool(ctx, url, 1)
	if err != nil {
		return err
	}
	defer pool.Close()

	artist, err := auth.CreateArtist(ctx, pool, args[1], args[2], time.Now())
	if err != nil {
		return err
	}
	fmt.Printf("created artist %s; the API will email them a setup link\n", artist.ID)
	return nil
}

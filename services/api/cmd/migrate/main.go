package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"hotpotato/api/internal/store"
)

func main() {
	databaseURL := os.Getenv("HP_DATABASE_URL")
	if databaseURL == "" {
		fmt.Fprintln(os.Stderr, "HP_DATABASE_URL is required")
		os.Exit(1)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	db, err := store.Open(ctx, databaseURL)
	if err != nil {
		logger.Error("open database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	if err := db.Migrate(ctx, logger); err != nil {
		logger.Error("migrate", "error", err)
		os.Exit(1)
	}
	logger.Info("migrations complete")
}

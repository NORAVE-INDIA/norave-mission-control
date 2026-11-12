// Command contract writes db/contract/store_v1.sql, a snapshot of the store
// tables (commerce, analytics) that Mission Control's database role can read:
// go run ./cmd/contract
// Run it after the store changes its tables, then review the diff.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/contract"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

const outFile = "db/contract/store_v1.sql"

func main() {
	if err := run(); err != nil {
		slog.Error("contract snapshot failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := config.LoadDotEnv(".env"); err != nil {
		return err
	}
	logging.Init(logging.OptionsFromEnv("MC", "35", os.Getenv))
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()

	out, err := contract.Snapshot(ctx, conn, contract.StoreSchemas, contract.StoreHeader)
	if err != nil {
		return err
	}
	if err := os.WriteFile(outFile, []byte(out), 0o644); err != nil { //nolint:gosec // a committed, non secret file
		return fmt.Errorf("write %s: %w", outFile, err)
	}
	slog.Info("Wrote the store contract snapshot", "file", outFile)
	return nil
}

// Command migrate runs this repo's database migrations with goose:
// go run ./cmd/migrate up | down | status | version
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if err := config.LoadDotEnv(".env"); err != nil {
		return err
	}
	logging.Init(logging.OptionsFromEnv("MC", "35", os.Getenv))
	if len(args) == 0 {
		return errors.New("usage: migrate up | down | status | version")
	}
	cmd := strings.ToLower(args[0])
	switch cmd {
	case "up", "down", "status", "version":
	default:
		return fmt.Errorf("unknown command %q (use up, down, status or version)", cmd)
	}

	// Migrations use the direct connection, not the pooler, when one is set.
	url := os.Getenv("DATABASE_URL_DIRECT")
	if url == "" {
		url = os.Getenv("DATABASE_URL")
	}
	if url == "" {
		return errors.New("DATABASE_URL is empty")
	}
	conn, err := sql.Open("pgx", url)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = conn.Close() }()

	goose.SetBaseFS(db.Migrations)
	goose.SetTableName(db.VersionTable)
	goose.SetLogger(gooseLogger{})
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	err = goose.RunContext(context.Background(), cmd, conn, "migrations")
	if errors.Is(err, goose.ErrNoMigrationFiles) {
		slog.Info("No migrations yet, nothing to do")
		return nil
	}
	return err
}

// gooseLogger sends goose's own lines through slog.
type gooseLogger struct{}

func (gooseLogger) Fatalf(format string, v ...any) {
	slog.Error(strings.TrimSpace(fmt.Sprintf(format, v...)))
	os.Exit(1)
}

func (gooseLogger) Printf(format string, v ...any) {
	slog.Info(strings.TrimSpace(fmt.Sprintf(format, v...)))
}

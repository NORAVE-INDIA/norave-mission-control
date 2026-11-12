// Command migrate runs this repo's database migrations with goose:
// go run ./cmd/migrate up | down | status | version | reset
// It connects as the migrator role with MIGRATION_DATABASE_URL, never as the app role.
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
		return errors.New("usage: migrate up | down | status | version | reset")
	}
	cmd := strings.ToLower(args[0])
	switch cmd {
	case "up", "down", "status", "version", "reset":
	default:
		return fmt.Errorf("unknown command %q (use up, down, status, version or reset)", cmd)
	}

	// Only the migrator role can change the schema, so there is no fallback to
	// DATABASE_URL (the app role).
	url := os.Getenv("MIGRATION_DATABASE_URL")
	if url == "" {
		return errors.New("MIGRATION_DATABASE_URL is empty (the migrator role's direct URL)")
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
	// Migrations from two branches can land on dev in either order. Each one
	// changes its own tables, so one older than the newest applied is still run.
	err = goose.RunWithOptionsContext(context.Background(), cmd, conn, "migrations", nil, goose.WithAllowMissing())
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

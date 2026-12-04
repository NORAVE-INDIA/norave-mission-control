package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/expenses"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/r2"
)

// billCleanupJob removes bills uploaded for an expense that was never saved, a day after they were uploaded (9c).
// Attached bills are never touched: they are tax records, and the database refuses deleting them.
func billCleanupJob(ctx context.Context) error {
	cfg, err := config.LoadForJobs(os.Getenv)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is empty")
	}
	if !cfg.MediaConfigured() {
		return fmt.Errorf("bill storage (R2 settings are missing): %w", errNotSetUp)
	}
	store, err := r2.New(r2.Config{AccountID: cfg.R2AccountID, AccessKeyID: cfg.R2AccessKeyID, SecretAccessKey: cfg.R2SecretAccessKey})
	if err != nil {
		return err
	}
	pool, err := db.Open(cfg.DatabaseURL, "norave-mc-bill-cleanup")
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	removed, failed, err := expenses.CleanupBills(ctx, dbq.New(pool), store, cfg.R2PrivateBucket, time.Now())
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "Bill cleanup finished", "bills_removed", removed, "bills_left_for_next_run", failed)
	if failed > 0 {
		return fmt.Errorf("%d bills never attached could not be removed", failed)
	}
	return nil
}

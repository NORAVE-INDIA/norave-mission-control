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
)

// recurringCostsJob adds the month's expense for every recurring cost whose day has come (11c). Each cost and month is
// added once, ever, so running it every tick (or twice) adds nothing new.
func recurringCostsJob(ctx context.Context) error {
	cfg, err := config.LoadForJobs(os.Getenv)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is empty")
	}
	pool, err := db.Open(cfg.DatabaseURL, "norave-mc-recurring-costs")
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	added, paused, err := expenses.NewService(pool, time.Now).AddDue(ctx)
	if added > 0 || paused > 0 {
		slog.InfoContext(ctx, fmt.Sprintf("Recurring costs: %d added, %d paused themselves", added, paused))
	}
	return err
}

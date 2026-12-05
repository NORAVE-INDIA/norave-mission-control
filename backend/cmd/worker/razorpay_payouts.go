package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/payouts"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
)

// razorpaySettlementsJob reads Razorpay's record of this month's and last month's payouts (Phase 10). Without live
// keys it is not set up. Razorpay refusing the keys or being down is kept for the Settlements screen and logged as a
// warning; it does not fail the tick, which would mark every half hourly run failed for an outside problem.
func razorpaySettlementsJob(ctx context.Context) error {
	cfg, err := config.LoadForJobs(os.Getenv)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is empty")
	}
	// The jobs loader leaves the Vault keys out; this job reads the Razorpay keys from the Vault, so it loads the master key.
	if err := loadVaultMasterKey(&cfg, os.Getenv); err != nil {
		return fmt.Errorf("the Vault key is missing: %w", err)
	}
	pool, err := db.Open(cfg.DatabaseURL, "norave-mc-razorpay-payouts")
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	res, err := payouts.NewService(pool, payouts.VaultKeys(pool, cfg.VaultMasterKey), time.Now).Sync(ctx)
	if errors.Is(err, payouts.ErrNotSetUp) {
		return fmt.Errorf("razorpay live keys: %w", errNotSetUp)
	}
	if err != nil {
		return err
	}
	if res.Problem != "" {
		slog.WarnContext(ctx, "Razorpay settlements were not checked this time", "problem", res.Problem)
	}
	return nil
}

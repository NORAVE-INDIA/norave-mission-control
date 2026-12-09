package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/integrations"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/shiprocket"
)

func init() { jobs["address_checks"] = addressChecksJob }

// addressChecksJob checks the delivery address of every new paid order before dispatch (Phase 5a1): what the
// address shows on its own, and whether any courier reaches its pin code, asked of Shiprocket when it is set up.
func addressChecksJob(ctx context.Context) error {
	cfg, pool, _, err := publishJobSetup("address-checks", false)
	if err != nil {
		return err
	}
	defer pool.Close()
	s := orders.NewService(pool)
	if err := loadVaultMasterKey(&cfg, os.Getenv); err == nil {
		s.WithShiprocket(func(ctx context.Context) (*shiprocket.Client, error) {
			return integrations.ShiprocketNow(ctx, pool, cfg.VaultMasterKey, cfg.DevShiprocketBase)
		}, false) // the check only reads couriers; it never books
	} else {
		slog.WarnContext(ctx, "Addresses are checked without asking Shiprocket: the Vault key is not there", "error", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	checked, flagged, err := s.CheckAddresses(ctx)
	if checked > 0 {
		slog.InfoContext(ctx, fmt.Sprintf("Checked %d delivery addresses, %d need a look", checked, flagged))
	}
	return err
}

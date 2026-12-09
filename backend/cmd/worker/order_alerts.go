package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/integrations"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

func init() { jobs["order_alerts"] = orderAlertsJob }

// orderAlertsJob emails the team about each newly paid order, once per order (S9a-4d). The email settings come from
// Integrations, so the job needs the Vault key; without it, or without email set up, the tick skips it quietly.
func orderAlertsJob(ctx context.Context) error {
	cfg, pool, _, err := publishJobSetup("order-alerts", false)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := loadVaultMasterKey(&cfg, os.Getenv); err != nil {
		return fmt.Errorf("order alerts need VAULT_MASTER_KEY to read the email settings: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	m, err := integrations.MailerNow(ctx, pool, cfg.VaultMasterKey)
	if err != nil {
		return fmt.Errorf("email settings: %w", err)
	}
	if m.Sender == nil {
		return fmt.Errorf("order alerts need Gmail or Resend in Integrations: %w", errNotSetUp)
	}
	s := orders.NewService(pool).WithMediaBase(cfg.MediaPublicBaseURL)
	_, err = s.SendAlerts(ctx, m.Sender, m.From, cfg.PublicBaseURL)
	// Requests to cancel (S10a1-2) go to the same people, in the same run.
	_, cerr := s.SendCancelAlerts(ctx, m.Sender, m.From, cfg.PublicBaseURL)
	// New Help with this order tickets (S10a1-3) too.
	_, terr := s.SendTicketAlerts(ctx, m.Sender, m.From, cfg.PublicBaseURL)
	return errors.Join(err, cerr, terr)
}

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/googlesearch"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/integrations"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func init() { jobs["google_search"] = googleSearchJob }

// googleSearchJob reads what Google Search Console says about the store (R8b), once a day although every tick asks.
// Without a key it is not set up. Google refusing or not answering is kept for the Google search page and does not fail
// the tick.
func googleSearchJob(ctx context.Context) error {
	cfg, pool, _, err := publishJobSetup("google-search", false)
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	item, err := dbq.New(pool).GetIntegrationItem(ctx, integrations.GoogleSearchItem)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("search console key: %w", errNotSetUp)
	}
	if err != nil {
		return fmt.Errorf("find the search console key: %w", err)
	}
	problem, err := googlesearch.NewService(pool, time.Now).Sync(ctx, googlesearch.Saved{ChangedAt: item.UpdatedAt, Open: func(ctx context.Context) (string, error) {
		if err := loadVaultMasterKey(&cfg, os.Getenv); err != nil {
			return "", fmt.Errorf("the Vault key is missing: %w", err)
		}
		in, _ := integrations.Find(integrations.GoogleSearchKey)
		values, err := integrations.Values(ctx, pool, cfg.VaultMasterKey, in)
		return values["service_account_key"], err
	}})
	if err != nil {
		return err
	}
	if problem != "" {
		slog.WarnContext(ctx, "Google search numbers were not read this time", "problem", problem)
	}
	return nil
}

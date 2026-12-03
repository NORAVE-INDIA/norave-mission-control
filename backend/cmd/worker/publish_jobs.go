package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/indexnow"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/live"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

// publishJobSetup opens what the publishing jobs need: the database and the store client. A missing store
// address or key list is returned as errNotSetUp, so the tick skips the job quietly in development.
func publishJobSetup(name string, needStore bool) (cfg config.Config, pool *pgxpool.Pool, client *outbox.Client, err error) {
	cfg, err = config.LoadForJobs(os.Getenv)
	if err != nil {
		return cfg, nil, nil, fmt.Errorf("settings: %w", err)
	}
	if cfg.DatabaseURL == "" {
		return cfg, nil, nil, errors.New("DATABASE_URL is empty")
	}
	for _, k := range cfg.InternalKeys {
		logging.RegisterSecret(base64.StdEncoding.EncodeToString(k.Key))
	}
	client, cerr := outbox.NewClient(cfg.StoreInternalURL, cfg.InternalKeys, nil, nil)
	if cerr != nil && needStore {
		return cfg, nil, nil, fmt.Errorf("store calls (STORE_INTERNAL_URL or INTERNAL_HMAC_KEYS): %w", errNotSetUp)
	}
	p, err := db.Open(cfg.DatabaseURL, "norave-mc-"+name)
	if err != nil {
		return cfg, nil, nil, err
	}
	return cfg, p, client, nil
}

// liveNote tells open Mission Control screens that a job changed topic (S12g-2c), only when it changed anything, so
// a quiet tick wakes no screen. Without the live settings it sends nothing.
func liveNote(ctx context.Context, cfg config.Config, topic string, changed int) {
	if changed > 0 {
		live.New(cfg.LiveNotifyURL, cfg.LiveSecret).Send(ctx, "mc", topic, "")
	}
}

// outboxDispatchJob sends up to 50 waiting store calls, then removes sent rows older than 30 days.
func outboxDispatchJob(ctx context.Context) error {
	cfg, pool, client, err := publishJobSetup("outbox-dispatch", true)
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	d := outbox.NewDispatcher(pool, client).WithAfterSent(indexnow.New(pool, cfg.StorePublicURL, cfg.Env == config.EnvProduction).AfterSent)
	sent, err := d.RunDue(ctx)
	if err != nil {
		return err
	}
	purged, err := d.Purge(ctx)
	if err != nil {
		return fmt.Errorf("remove old sent calls: %w", err)
	}
	slog.InfoContext(ctx, "Store calls sent", "sent", sent, "old_rows_removed", purged)
	return nil
}

// priceSwitchJob switches the live price of products whose scheduled price has started or whose sale ended.
func priceSwitchJob(ctx context.Context) error {
	cfg, pool, client, err := publishJobSetup("price-switch", false)
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	svc := catalog.NewService(pool, cfg.MediaPublicBaseURL, nil).WithOutbox(outbox.NewDispatcher(pool, client))
	switched, err := svc.SwitchPrices(ctx)
	liveNote(ctx, cfg, "stock", switched)
	return err
}

// parcelsDeliveredJob marks delivered, as the courier, every order whose parcel Shiprocket says is delivered. The
// Delivered email it queues goes out with the outbox dispatch that runs next in the tick.
func parcelsDeliveredJob(ctx context.Context) error {
	cfg, pool, _, err := publishJobSetup("parcels-delivered", false)
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	moved, err := orders.NewService(pool).DeliverFromCourier(ctx)
	if moved > 0 {
		slog.InfoContext(ctx, "Orders the courier delivered marked delivered", "orders", moved)
	}
	liveNote(ctx, cfg, "orders", moved)
	return err
}

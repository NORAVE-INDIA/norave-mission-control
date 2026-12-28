package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/r2"
)

// lightenFor is how long one run starts new photos: well inside the job's 10 minutes, whatever ran before it.
const lightenFor = 3 * time.Minute

// mediaLightenJob saves photos made by an older rule again: smaller files, and one at the photo's own width. A photo that
// cannot be read is logged and tried again next time, never a failed run: its old files still work.
func mediaLightenJob(ctx context.Context) error {
	cfg, err := config.LoadForJobs(os.Getenv)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is empty")
	}
	if !cfg.MediaConfigured() {
		return fmt.Errorf("media storage (R2 settings are missing): %w", errNotSetUp)
	}
	store, err := r2.New(r2.Config{AccountID: cfg.R2AccountID, AccessKeyID: cfg.R2AccessKeyID, SecretAccessKey: cfg.R2SecretAccessKey})
	if err != nil {
		return err
	}
	pool, err := db.Open(cfg.DatabaseURL, "norave-mc-media-lighten")
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, lightenFor+time.Minute)
	defer cancel()
	svc := media.NewService(pool, store, media.Settings{PublicBucket: cfg.R2Bucket, PrivateBucket: cfg.R2PrivateBucket}, time.Now)
	res, err := svc.Lighten(ctx, lightenFor)
	if err != nil {
		return err
	}
	if res.Saved+res.Failed+res.Left > 0 {
		slog.InfoContext(ctx, "Older photos saved again, lighter and at their full width", "photos", res.Saved, "failed", res.Failed, "left_for_next_run", res.Left)
	}
	return nil
}

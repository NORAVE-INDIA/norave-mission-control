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
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/r2"
)

// mediaCleanupJob ends uploads that were announced but never confirmed within
// an hour: their quarantined file is deleted and they become failed.
func mediaCleanupJob(ctx context.Context) error {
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
	pool, err := db.Open(cfg.DatabaseURL, "norave-mc-media-cleanup")
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	return mediaCleanup(ctx, dbq.New(pool), store, cfg.R2PrivateBucket, time.Now())
}

// mediaCleanup runs the cleanup and logs how many uploads it ended. It fails
// when a file could not be removed, so the run shows up as a problem and the
// next run tries again.
func mediaCleanup(ctx context.Context, q media.CleanupQueries, store media.CleanupStore, privateBucket string, now time.Time) error {
	res, err := media.CleanupPending(ctx, q, store, privateBucket, now)
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "Media cleanup finished", "uploads_ended", res.Ended, "uploads_left_for_next_run", res.Failed)
	if res.Failed > 0 {
		return fmt.Errorf("%d unfinished uploads could not be removed", res.Failed)
	}
	return nil
}

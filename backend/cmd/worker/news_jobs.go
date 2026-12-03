package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/news"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func init() {
	jobs["news_purge"] = newsPurgeJob
	jobs["sign_in_prune"] = signInPruneJob
}

// signInPruneJob clears the wrong sign in tries of addresses not tried for a day and no longer locked out
// (opening check 2, S14b), so the table holds only what a lock needs.
func signInPruneJob(ctx context.Context) error {
	_, pool, _, err := publishJobSetup("sign-in-prune", false)
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	now := time.Now()
	n, err := dbq.New(pool).PruneSignInTries(ctx, dbq.PruneSignInTriesParams{Before: now.Add(-24 * time.Hour), Now: now})
	if err != nil {
		return err
	}
	if n > 0 {
		slog.InfoContext(ctx, "Old sign in tries cleared", "removed", n)
	}
	return nil
}

// newsPurgeJob removes what team members saw more than 60 days ago (Blinking Dot, S10a1-4): news reaches back 30
// days, so older seen rows are not needed.
func newsPurgeJob(ctx context.Context) error {
	_, pool, _, err := publishJobSetup("news-purge", false)
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	n, err := news.NewService(pool, false, time.Now).Purge(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		slog.InfoContext(ctx, "Old seen news removed", "removed", n)
	}
	return nil
}

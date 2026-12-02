package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/news"
)

func init() { jobs["news_purge"] = newsPurgeJob }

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

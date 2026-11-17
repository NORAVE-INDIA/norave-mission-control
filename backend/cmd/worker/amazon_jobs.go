package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/amazon"
)

// amazonPurgeJob removes Amazon checks older than 90 days. It needs only the database: the Amazon keys stay
// with the API, which reads Amazon when the Amazon page asks.
func amazonPurgeJob(ctx context.Context) error {
	_, pool, _, err := publishJobSetup("amazon-purge", false)
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	n, err := amazon.NewService(pool, time.Now).Purge(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		slog.InfoContext(ctx, "Old Amazon checks removed", "removed", n)
	}
	return nil
}

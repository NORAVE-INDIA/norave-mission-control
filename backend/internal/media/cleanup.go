package media

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// CleanupBatch is the most unfinished uploads one run of the job ends.
const CleanupBatch = 500

// abandoned is the reason shown for an upload nobody confirmed.
const abandoned = "The upload was never finished."

// CleanupQueries is the part of dbq.Queries the cleanup job uses.
type CleanupQueries interface {
	ListStalePendingMedia(ctx context.Context, arg dbq.ListStalePendingMediaParams) ([]string, error)
	MarkMediaFailed(ctx context.Context, arg dbq.MarkMediaFailedParams) error
}

// CleanupStore removes quarantined files.
type CleanupStore interface {
	Delete(ctx context.Context, bucket, key string) error
}

// CleanupResult says what a run did.
type CleanupResult struct {
	Ended  int
	Failed int // uploads left for the next run because their file could not be removed
}

// CleanupPending ends uploads that were announced but never confirmed within
// PendingMaxAge: the quarantined file is deleted and the upload becomes failed.
// Safe to run twice.
func CleanupPending(ctx context.Context, q CleanupQueries, store CleanupStore, privateBucket string, now time.Time) (CleanupResult, error) {
	return cleanupPending(ctx, q, store, privateBucket, now, nil)
}

// CleanupPendingFor is CleanupPending for one person's own unfinished uploads.
// Starting a new upload runs it first, so old leftovers never get in the way.
func CleanupPendingFor(ctx context.Context, q CleanupQueries, store CleanupStore, privateBucket string, now time.Time, ownerID string) (CleanupResult, error) {
	return cleanupPending(ctx, q, store, privateBucket, now, &ownerID)
}

func cleanupPending(ctx context.Context, q CleanupQueries, store CleanupStore, privateBucket string, now time.Time, owner *string) (CleanupResult, error) {
	ids, err := q.ListStalePendingMedia(ctx, dbq.ListStalePendingMediaParams{Cutoff: now.Add(-PendingMaxAge), Owner: owner, MaxRows: CleanupBatch})
	if err != nil {
		return CleanupResult{}, fmt.Errorf("list unfinished uploads: %w", err)
	}
	var res CleanupResult
	for _, id := range ids {
		if err := store.Delete(ctx, privateBucket, QuarantineKey(id)); err != nil {
			slog.WarnContext(ctx, "could not remove an unfinished upload, will retry", "asset_id", id, "error", err)
			res.Failed++
			continue
		}
		reason := abandoned
		if err := q.MarkMediaFailed(ctx, dbq.MarkMediaFailedParams{ID: id, Reason: &reason}); err != nil {
			return res, fmt.Errorf("end unfinished upload: %w", err)
		}
		res.Ended++
	}
	return res, nil
}

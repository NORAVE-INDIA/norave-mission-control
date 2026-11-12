package media

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// discarded is the reason kept for an upload its owner removed.
const discarded = "You removed this upload."

// DiscardUpload lets a person remove one of their own unfinished uploads: it
// becomes failed and its quarantined file is deleted. It is the way out when
// the pending limit is reached. Someone else's upload, or one that does not
// exist, is not found. An upload already added to the library is refused, and
// one that already failed answers success without doing anything.
func (s *Service) DiscardUpload(ctx context.Context, actor Actor, id string) error {
	ended := false
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		cur, err := q.LockMediaAsset(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (cur.UploadedBy == nil || *cur.UploadedBy != actor.ID)) {
			return notFound()
		}
		if err != nil {
			return fmt.Errorf("lock upload: %w", err)
		}
		switch cur.Status {
		case "ready":
			return problem(http.StatusConflict, "NOT_PENDING", "This image is already in the library. Delete it from there instead.")
		case "failed":
			return nil
		}
		reason := discarded
		if err := q.MarkMediaFailed(ctx, dbq.MarkMediaFailedParams{ID: id, Reason: &reason}); err != nil {
			return fmt.Errorf("end upload: %w", err)
		}
		ended = true
		return record(ctx, q, actor, audit.ActionMediaUploadDiscarded, id,
			map[string]any{"filename": cur.OriginalFilename, "status": "pending"}, map[string]any{"status": "failed"})
	})
	if err != nil || !ended {
		return err
	}
	dctx, cancel := detach(ctx)
	defer cancel()
	s.dropQuarantine(dctx, id)
	return nil
}

package media

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// FillCutout reads a picture uploaded before cut-outs were read (its corners and
// model box are unknown) from its master copy, once, and saves what the pixels
// say, so it can be checked as a lookbook look without uploading it again. A
// picture already read, missing, or without a master is left as it is.
func (s *Service) FillCutout(ctx context.Context, id string) error {
	row, err := s.q.GetMediaCutout(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find picture: %w", err)
	}
	if row.ClearCorners != nil || row.MasterKey == nil || *row.MasterKey == "" {
		return nil
	}
	data, err := s.store.Get(ctx, s.set.PrivateBucket, *row.MasterKey, maxMaster)
	if err != nil {
		return s.storageError(ctx, err)
	}
	img, err := process.DecodeStored(data)
	if err != nil {
		return fmt.Errorf("read master: %w", err)
	}
	c := process.ReadCutout(img)
	if err := s.q.SetMediaCutout(ctx, dbq.SetMediaCutoutParams{ID: id, ClearCorners: &c.ClearCorners, SubjectBox: subjectBox(c)}); err != nil {
		return fmt.Errorf("save cut-out: %w", err)
	}
	slog.InfoContext(ctx, "Older picture read for the lookbook check", "picture", id, "see_through", c.ClearCorners)
	return nil
}

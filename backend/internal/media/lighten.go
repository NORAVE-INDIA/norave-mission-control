package media

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
)

// LightenResult says what a run did.
type LightenResult struct {
	Saved  int
	Left   int
	Failed int
}

// Lighten saves pictures made with less encoder effort again, from their masters, until none is left or no time is
// left for one more. The crops, words and sharpness stay the same, only the files are smaller. Safe to run twice.
//
// shortcut: the old files stay in storage for good, also after a later crop or the trash (published pages and emails
// may show them), clear them if storage ever nears its free limit.
func (s *Service) Lighten(ctx context.Context, budget time.Duration) (LightenResult, error) {
	ids, err := s.q.ListHeavyMedia(ctx, process.WebPEffort)
	if err != nil {
		return LightenResult{}, fmt.Errorf("list photos to make lighter: %w", err)
	}
	res := LightenResult{Left: len(ids)}
	stop := s.now().Add(budget)
	var lastID string
	var lastErr error
	for _, id := range ids {
		if ctx.Err() != nil || !s.now().Before(stop) {
			break
		}
		res.Left--
		if err := s.lightenOne(ctx, id); err != nil {
			var p *httpapi.Problem
			if errors.As(err, &p) && (p.Code == "CONFLICT" || p.Code == "NOT_FOUND") {
				continue // changed or trashed meanwhile: its new files are already light, or not needed
			}
			res.Failed++
			lastID, lastErr = id, err
			continue
		}
		res.Saved++
	}
	// One line a run, not one a photo: staging holds a hundred old test photos that never had files.
	if lastErr != nil {
		slog.WarnContext(ctx, "Some photos could not be made lighter, they are tried again next time", "photos", res.Failed, "last_asset_id", lastID, "error", lastErr)
	}
	return res, nil
}

func (s *Service) lightenOne(ctx context.Context, id string) error {
	row, err := s.q.GetMediaAsset(ctx, id)
	if err != nil {
		return fmt.Errorf("read media: %w", err)
	}
	return s.recut(ctx, nil, row, nil, decodeCrops(row.Crops))
}

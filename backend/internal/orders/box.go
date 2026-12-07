package orders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Proof for a claim (13b-3b): the box an order went out in. Couriers and Shiprocket settle weight and damage
// disputes on its weight and size, so they are asked at packing and kept with the order.

// Limits of a box: up to 50 kg and 2 m a side.
const (
	maxWeightG = 50000
	maxSideCM  = 200
)

// Box is the box as packed.
type Box struct {
	WeightG  int `json:"weight_g"`
	LengthCM int `json:"length_cm"`
	WidthCM  int `json:"width_cm"`
	HeightCM int `json:"height_cm"`
}

// BoxInfo is the box on the order page, with who recorded it last.
type BoxInfo struct {
	Box
	By string    `json:"by"`
	At time.Time `json:"at"`
	// The packing photo, when one was added; the picture itself is served only to people who see the address.
	HasPhoto bool       `json:"has_photo"`
	PhotoBy  string     `json:"photo_by"`
	PhotoAt  *time.Time `json:"photo_at"`
}

// Check answers the fields to fix, or nil; the chat tools check a box with it before the person is asked.
func (p Box) Check() error {
	bad := map[string]string{}
	if p.WeightG < 1 || p.WeightG > maxWeightG {
		bad["box.weight_g"] = "Weigh the packed box, 1 to " + strconv.Itoa(maxWeightG) + " grams."
	}
	for key, n := range map[string]int{"box.length_cm": p.LengthCM, "box.width_cm": p.WidthCM, "box.height_cm": p.HeightCM} {
		if n < 1 || n > maxSideCM {
			bad[key] = "Measure the box, 1 to " + strconv.Itoa(maxSideCM) + " cm."
		}
	}
	if len(bad) == 0 {
		return nil
	}
	return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "VALIDATION", Message: "Please check the box's weight and size.", Fields: bad}
}

func (p Box) audit() map[string]any {
	return map[string]any{"weight_g": p.WeightG, "size_cm": fmt.Sprintf("%d x %d x %d", p.LengthCM, p.WidthCM, p.HeightCM)}
}

func saveBox(ctx context.Context, q *dbq.Queries, a Actor, id string, p Box) error {
	var by *string
	if auth.IsUUID(a.ID) {
		by = &a.ID
	}
	return q.SaveOrderBox(ctx, dbq.SaveOrderBoxParams{OrderID: id, WeightG: int32(p.WeightG), LengthCm: int32(p.LengthCM), //nolint:gosec // checked above
		WidthCm: int32(p.WidthCM), HeightCm: int32(p.HeightCM), CreatedBy: by, ByName: nameOf(a)}) //nolint:gosec // checked above
}

// boxOfRow is the box as saved.
func boxOfRow(r dbq.OrderBoxRow) Box {
	return Box{WeightG: int(r.WeightG), LengthCM: int(r.LengthCm), WidthCM: int(r.WidthCm), HeightCM: int(r.HeightCm)}
}

// boxOf adds the box to an order page, when one was recorded.
func (s *Service) boxOf(ctx context.Context, d *Detail) error {
	p, err := s.q.OrderBox(ctx, d.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("order box: %w", err)
	}
	d.Box = &BoxInfo{Box: boxOfRow(p), By: p.BoxByName, At: p.BoxAt.UTC(), HasPhoto: p.PhotoKey != "", PhotoBy: p.PhotoByName, PhotoAt: p.PhotoAt}
	return nil
}

// sameBox answers a second Mark packed (a double tap, or another person a moment later): done when the box they sent
// is the one saved, refused when it differs, so a different weight is never dropped without a word.
func (s *Service) sameBox(ctx context.Context, id string, sent Box) func(o dbq.OrderForFulfilRow) error {
	return func(o dbq.OrderForFulfilRow) error {
		was, err := s.q.OrderBox(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // packed before the box was asked
		}
		if err != nil {
			return fmt.Errorf("order box: %w", err)
		}
		saved := boxOfRow(was)
		if saved == sent {
			return nil
		}
		return problem(http.StatusConflict, "ALREADY_PACKED", fmt.Sprintf("%s packed this order already, with a box of %d g, %d x %d x %d cm. Use Change the box if that is wrong.",
			was.BoxByName, saved.WeightG, saved.LengthCM, saved.WidthCM, saved.HeightCM))
	}
}

// boxSteps are the statuses an order's box can be corrected in: from packing until any claim is settled.
var boxSteps = map[string]bool{"packed": true, "shipped": true, "delivered": true, "returned": true}

// SetBox corrects the box of an order already packed, audited.
func (s *Service) SetBox(ctx context.Context, a Actor, id string, p Box) error {
	if err := p.Check(); err != nil {
		return err
	}
	if !uuidRe.MatchString(id) {
		return notFound()
	}
	var number string
	same := false
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		// Under the order's own lock, so a cancel or a dispatch cannot pass the status read.
		if err := q.LockOrderStep(ctx, id); err != nil {
			return err
		}
		o, err := q.OrderGet(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound()
		}
		if err != nil {
			return fmt.Errorf("get order: %w", err)
		}
		if !boxSteps[v(o.Status)] {
			return problem(http.StatusConflict, "NOT_PACKED", "The box is recorded when the order is packed.")
		}
		number = v(o.Number)
		var before map[string]any
		if was, err := q.OrderBox(ctx, id); err == nil {
			saved := boxOfRow(was)
			if saved == p {
				same = true // nothing changed: who recorded it stays as it was
				return nil
			}
			before = saved.audit()
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := saveBox(ctx, q, a, id, p); err != nil {
			return err
		}
		after := p.audit()
		after["number"] = number
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionParcelRecorded, Entity: "order", EntityID: id,
			Before: before, After: after})
	})
	if err != nil || same {
		return err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Box of order %s recorded by %s", number, a.Name), "weight_g", p.WeightG)
	return nil
}

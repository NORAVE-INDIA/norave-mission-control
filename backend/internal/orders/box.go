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
}

// check answers the fields to fix, or nil.
func (p Box) check() error {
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
		WidthCm: int32(p.WidthCM), HeightCm: int32(p.HeightCM), CreatedBy: by, ByName: a.Name}) //nolint:gosec // checked above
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
	d.Box = &BoxInfo{Box: Box{WeightG: int(p.WeightG), LengthCM: int(p.LengthCm), WidthCM: int(p.WidthCm), HeightCM: int(p.HeightCm)},
		By: p.BoxByName, At: p.BoxAt.UTC()}
	return nil
}

// boxSteps are the statuses an order's box can be corrected in: from packing until any claim is settled.
var boxSteps = map[string]bool{"packed": true, "shipped": true, "delivered": true, "returned": true}

// SetBox corrects the box of an order already packed, audited.
func (s *Service) SetBox(ctx context.Context, a Actor, id string, p Box) error {
	if err := p.check(); err != nil {
		return err
	}
	if !uuidRe.MatchString(id) {
		return notFound()
	}
	o, err := s.q.OrderGet(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound()
	}
	if err != nil {
		return fmt.Errorf("get order: %w", err)
	}
	if !boxSteps[v(o.Status)] {
		return problem(http.StatusConflict, "NOT_PACKED", "The box is recorded when the order is packed.")
	}
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		var before map[string]any
		if was, err := q.OrderBox(ctx, id); err == nil {
			before = Box{WeightG: int(was.WeightG), LengthCM: int(was.LengthCm), WidthCM: int(was.WidthCm), HeightCM: int(was.HeightCm)}.audit()
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := saveBox(ctx, q, a, id, p); err != nil {
			return err
		}
		after := p.audit()
		after["number"] = v(o.Number)
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionParcelRecorded, Entity: "order", EntityID: id,
			Before: before, After: after})
	})
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Box of order %s recorded by %s", v(o.Number), a.Name), "weight_g", p.WeightG)
	return nil
}

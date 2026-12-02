package orders

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Batch day (13b-4): many orders packed at once. Each order is packed on its own, exactly as Mark packed on its page
// does (its invoice issued in the same save), so one order refused never stops the rest.

// MaxTogether is how many orders one batch action takes, so a save stays quick.
const MaxTogether = 50

// PackItem is one chosen order: its id and the version the person saw.
type PackItem struct {
	ID      string `json:"id" validate:"max=40"`
	Version int    `json:"version" validate:"min=1"`
}

// PackResult is what happened to one chosen order: packed (with its new version and invoice) or refused, and why.
type PackResult struct {
	ID            string `json:"id"`
	Packed        bool   `json:"packed"`
	Version       int    `json:"version,omitempty"`
	InvoiceNumber string `json:"invoice_number,omitempty"`
	Code          string `json:"code,omitempty"`
	Message       string `json:"message,omitempty"`
}

// PackMany packs the chosen orders into the same kind of box, one by one, and answers each order's outcome.
func (s *Service) PackMany(ctx context.Context, a Actor, items []PackItem, box Box) ([]PackResult, error) {
	if len(items) == 0 || len(items) > MaxTogether {
		return nil, problem(http.StatusBadRequest, "VALIDATION", "Choose between 1 and 50 orders.")
	}
	// The box is the same for all: a wrong one is said once, before any order is touched.
	if err := box.check(); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]PackResult, 0, len(items))
	var packed []string
	for _, it := range items {
		if seen[it.ID] {
			continue
		}
		seen[it.ID] = true
		r := PackResult{ID: it.ID}
		if ctx.Err() != nil {
			// The time ran out: the rest are left as they were and said so, never half packed.
			r.Code, r.Message = "NOT_PACKED", "There was not time to pack it. Try it again."
			out = append(out, r)
			continue
		}
		m, err := s.Pack(ctx, a, it.ID, it.Version, box)
		var p *httpapi.Problem
		switch {
		case err == nil:
			r.Packed, r.Version, r.InvoiceNumber = true, m.Version, m.InvoiceNumber
			packed = append(packed, it.ID)
		case errors.As(err, &p):
			r.Code, r.Message = p.Code, p.Message
		default:
			slog.WarnContext(ctx, "An order could not be packed with the others", "order_id", it.ID, "error", err)
			r.Code, r.Message = "NOT_PACKED", "It could not be packed just now. Try it again."
		}
		out = append(out, r)
	}
	// Each order has its own audit row from Pack; this one says they were packed together, and by whom.
	if len(packed) > 0 {
		if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrdersPackedTogether, Entity: "order",
			After: map[string]any{"orders": packed, "packed": len(packed), "refused": len(out) - len(packed), "parcel": box.audit()}}); err != nil {
			slog.ErrorContext(ctx, "Orders packed together but the batch audit row was not written", "error", err)
		}
	}
	return out, nil
}

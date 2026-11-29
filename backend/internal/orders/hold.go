package orders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Hold and team notes (S10a1-2, step 13b-2a). Both are Mission Control's own and never reach the store or the shopper.
// A held order cannot be packed or dispatched until a person releases it.

// Hold is why an order is held and who held it.
type Hold struct {
	Reason string    `json:"reason"`
	By     string    `json:"by"`
	At     time.Time `json:"at"`
}

// Note is one team note on an order.
type Note struct {
	Body string    `json:"body"`
	By   string    `json:"by"`
	At   time.Time `json:"at"`
}

// holdable is where a hold makes sense: the order has not left us yet.
var holdable = map[string]bool{"paid": true, "packed": true}

// holdAndNotes adds the hold and, for people who see contact details, the team notes to an order.
func (s *Service) holdAndNotes(ctx context.Context, d *Detail, withContact bool) error {
	if holdable[d.Status] {
		h, err := s.q.OrderHold(ctx, d.ID)
		switch {
		case err == nil:
			d.Hold = &Hold{Reason: h.Reason, By: h.CreatedByName, At: h.CreatedAt.UTC()}
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("order hold: %w", err)
		}
	}
	if !withContact {
		return nil
	}
	notes, err := s.q.OrderNotes(ctx, d.ID)
	if err != nil {
		return fmt.Errorf("order notes: %w", err)
	}
	d.Notes = make([]Note, 0, len(notes))
	for _, n := range notes {
		d.Notes = append(d.Notes, Note{Body: n.Body, By: n.CreatedByName, At: n.CreatedAt.UTC()})
	}
	return nil
}

// onHold refuses a step on a held order, naming the reason.
func onHold(o dbq.OrderForFulfilRow) error {
	if o.HoldReason == "" {
		return nil
	}
	return problem(http.StatusConflict, "ON_HOLD", "This order is on hold: "+o.HoldReason+". Release the hold first.")
}

// HoldOrder holds an order that has not left us, with a reason. Holding an order already held changes nothing.
func (s *Service) HoldOrder(ctx context.Context, a Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 3 || n > 300 {
		return fieldProblem(map[string]string{"reason": "Say why, in a few words."})
	}
	o, err := s.read(ctx, id)
	if err != nil {
		return err
	}
	if !holdable[v(o.Status)] {
		return problem(http.StatusConflict, "CANNOT_HOLD", "This order is "+statusWords[v(o.Status)]+", so it cannot be held.")
	}
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		n, err := q.HoldOrder(ctx, dbq.HoldOrderParams{OrderID: id, Reason: reason, CreatedBy: staffID(a), CreatedByName: a.Name})
		if err != nil || n == 0 {
			return err
		}
		slog.InfoContext(ctx, fmt.Sprintf("Order %s held by %s", v(o.Number), a.Name), "reason", reason)
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrderHeld, Entity: "order", EntityID: id,
			After: map[string]any{"number": v(o.Number), "reason": reason}})
	})
}

// ReleaseHold lets a held order be packed and dispatched again. An order not held changes nothing.
func (s *Service) ReleaseHold(ctx context.Context, a Actor, id string) error {
	o, err := s.read(ctx, id)
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		reason, err := q.ReleaseHold(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		slog.InfoContext(ctx, fmt.Sprintf("Hold on order %s released by %s", v(o.Number), a.Name))
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrderReleased, Entity: "order", EntityID: id,
			Before: map[string]any{"number": v(o.Number), "reason": reason}, After: map[string]any{"number": v(o.Number)}})
	})
}

// AddNote writes a team note on an order. The note's words stay out of the audit log and the logs, since a note may
// carry the shopper's details; the audit row says a note was added.
func (s *Service) AddNote(ctx context.Context, a Actor, id, body string) error {
	body = strings.TrimSpace(body)
	if n := utf8.RuneCountInString(body); n < 1 || n > 1000 {
		return fieldProblem(map[string]string{"body": "Write the note, up to 1,000 characters."})
	}
	o, err := s.read(ctx, id)
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		if err := q.AddOrderNote(ctx, dbq.AddOrderNoteParams{OrderID: id, Body: body, CreatedBy: staffID(a), CreatedByName: a.Name}); err != nil {
			return err
		}
		slog.InfoContext(ctx, fmt.Sprintf("Note added to order %s by %s", v(o.Number), a.Name))
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrderNoted, Entity: "order", EntityID: id,
			After: map[string]any{"number": v(o.Number)}})
	})
}

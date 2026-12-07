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
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Came back to us (13b-3c): a parcel on its way that returned to us. The people who pack mark it with the reason;
// the order then waits for Send again (a new tracking number, the shopper emailed it) or, in 13b-3d, a refund.

// CameBackReasons are the reasons a parcel comes back, in plain words for the screen and the audit log.
var CameBackReasons = map[string]string{
	"refused":       "Refused by the shopper",
	"not_at_home":   "Nobody at home",
	"wrong_address": "A wrong address",
	"other":         "Something else",
}

// CameBackInput is the form: the reason and a note (needed for "other").
type CameBackInput struct {
	Reason string `json:"reason" validate:"max=40"`
	Note   string `json:"note" validate:"max=1200"`
}

// CameBack is an order's open mark, shown on the order.
type CameBack struct {
	Reason string    `json:"reason"`
	Words  string    `json:"words"`
	Note   string    `json:"note"`
	By     string    `json:"by"`
	At     time.Time `json:"at"`
}

// Check is the form's check, for a preview made elsewhere (the chat tools).
func (in CameBackInput) Check() error {
	_, err := in.clean()
	return err
}

func (in CameBackInput) clean() (CameBackInput, error) {
	out := CameBackInput{Reason: strings.TrimSpace(in.Reason), Note: strings.TrimSpace(in.Note)}
	bad := map[string]string{}
	if _, ok := CameBackReasons[out.Reason]; !ok {
		bad["reason"] = "Choose why it came back."
	}
	switch n := utf8.RuneCountInString(out.Note); {
	case n > 300:
		bad["note"] = "Keep the note to 300 letters."
	case n < 3 && out.Reason == "other":
		bad["note"] = "Say what happened, in a few words."
	}
	if len(bad) > 0 {
		return out, fieldProblem(bad)
	}
	return out, nil
}

// MarkCameBack marks an order on its way as come back to us, once, audited.
func (s *Service) MarkCameBack(ctx context.Context, a Actor, id string, in CameBackInput) error {
	in, err := in.clean()
	if err != nil {
		return err
	}
	if !uuidRe.MatchString(id) {
		return notFound()
	}
	var number string
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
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
		if v(o.Status) != "shipped" {
			return problem(http.StatusConflict, "NOT_ON_ITS_WAY", "Only a parcel on its way can come back to us.")
		}
		number = v(o.Number)
		var by *string
		if auth.IsUUID(a.ID) {
			by = &a.ID
		}
		if _, err := q.InsertParcelReturn(ctx, dbq.InsertParcelReturnParams{OrderID: id, Reason: in.Reason, Note: in.Note, CreatedBy: by, CreatedByName: nameOf(a)}); err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "23505" {
				return problem(http.StatusConflict, "ALREADY_BACK", "This parcel is already marked as come back to us.")
			}
			return err
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionParcelCameBack, Entity: "order", EntityID: id,
			After: map[string]any{"number": number, "reason": CameBackReasons[in.Reason], "note": in.Note}})
	})
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Order %s came back to us, marked by %s", number, a.Name), "reason", in.Reason)
	return nil
}

// SendAgain sends a parcel that came back to us out again: with a new courier or tracking number the tracking is
// corrected (the shopper is emailed it); with the same ones (the courier tries again) only the mark is settled. Either
// way the mark is settled in the same save, and the parcel's time on the road starts again.
func (s *Service) SendAgain(ctx context.Context, a Actor, id string, in TrackingInput) (Moved, error) {
	o, err := s.read(ctx, id)
	if err != nil {
		return Moved{}, err
	}
	if o.Courier == strings.TrimSpace(in.Courier) && strings.EqualFold(o.Awb, cleanTracking(in.Tracking)) {
		return s.settleBack(ctx, a, id, "sent_again", audit.ActionParcelSentAgain, map[string]any{"number": v(o.Number), "tracking": "unchanged"})
	}
	in.Reason = "Sent again after it came back to us"
	return s.correctTracking(ctx, a, id, in, audit.ActionParcelSentAgain, func(q *dbq.Queries) error {
		n, err := q.SettleParcelReturn(ctx, dbq.SettleParcelReturnParams{OrderID: id, How: "sent_again", ByName: nameOf(a)})
		if err != nil {
			return err
		}
		if n == 0 {
			return problem(http.StatusConflict, "NOT_BACK", "This parcel is not marked as come back to us. Use Correct the tracking instead.")
		}
		return nil
	})
}

// TakeBackMark settles a came back mark made by mistake, audited; the parcel is on its way as before.
func (s *Service) TakeBackMark(ctx context.Context, a Actor, id string) (Moved, error) {
	o, err := s.read(ctx, id)
	if err != nil {
		return Moved{}, err
	}
	return s.settleBack(ctx, a, id, "withdrawn", audit.ActionParcelMarkWithdrawn, map[string]any{"number": v(o.Number)})
}

// settleBack settles an order's open mark on its own (no tracking change), under the order's lock, audited.
func (s *Service) settleBack(ctx context.Context, a Actor, id, how, action string, after map[string]any) (Moved, error) {
	var version int32
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		if err := q.LockOrderStep(ctx, id); err != nil {
			return err
		}
		n, err := q.SettleParcelReturn(ctx, dbq.SettleParcelReturnParams{OrderID: id, How: how, ByName: nameOf(a)})
		if err != nil {
			return err
		}
		if n == 0 {
			return problem(http.StatusConflict, "NOT_BACK", "This parcel is not marked as come back to us.")
		}
		o, err := q.OrderGet(ctx, id)
		if err != nil {
			return err
		}
		version = v(o.Version)
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: action, Entity: "order", EntityID: id, After: after})
	})
	if err != nil {
		return Moved{}, err
	}
	return Moved{Status: "shipped", Version: int(version)}, nil
}

// nameOf is the person's name as kept beside a record: trimmed, never empty, at most 120 letters.
func nameOf(a Actor) string {
	n := strings.TrimSpace(a.Name)
	if n == "" {
		return "the team"
	}
	if r := []rune(n); len(r) > 120 {
		return string(r[:120])
	}
	return n
}

// cameBackOf adds an order's open mark to its page.
func (s *Service) cameBackOf(ctx context.Context, d *Detail) error {
	if d.Status != "shipped" {
		return nil
	}
	r, err := s.q.OpenParcelReturn(ctx, d.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open parcel return: %w", err)
	}
	d.CameBack = &CameBack{Reason: r.Reason, Words: CameBackReasons[r.Reason], Note: r.Note, By: r.CreatedByName, At: r.CreatedAt.UTC()}
	return nil
}

package orders

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Book together on batch day (5a3): the chosen packed orders booked with Shiprocket, each with Shiprocket's pick for
// its pin code, one by one exactly as Book on its page, so one refused order never stops the rest. A round books for
// about bookBudget and says which are left; the screen asks again with those until none are.

// bookBudget is how long one round keeps starting bookings. The route has the long time limit (IsLongRoute), so the
// budget plus one slow booking still fits.
const bookBudget = 10 * time.Second

// BookResult is what happened to one chosen order: booked, or why not.
type BookResult struct {
	ID      string `json:"id"`
	Booked  bool   `json:"booked"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// BookRound is one round: the orders tried, those left for the next round, and why the round stopped early when
// Shiprocket cannot book any order now (the wallet, the pickup address, Shiprocket not answering).
type BookRound struct {
	Orders  []BookResult `json:"orders"`
	Left    []string     `json:"left"`
	Stopped string       `json:"stopped,omitempty"`
}

// stopsAll are the refusals that would refuse every other order too, so the round ends there, in batch words.
var stopsAll = map[string]string{
	"NOT_LIVE":              "Booking with Shiprocket works only on the live Mission Control. Use Download for Shiprocket here.",
	"SHIPROCKET_NOT_SET_UP": "Shiprocket is not set up. Save its API user under Integrations, or use Download for Shiprocket.",
	"NO_PICKUP":             "Shiprocket has no pickup address. Add one in Shiprocket and mark it primary, then book the rest.",
	"WALLET_LOW":            "The Shiprocket wallet is too low. Add money in Shiprocket, then book the rest.",
	"SHIPROCKET_DOWN":       "Shiprocket is not answering. Book the rest again in a moment.",
}

// BookMany books the chosen orders with Shiprocket's pick, one by one, for about bookBudget.
func (s *Service) BookMany(ctx context.Context, a Actor, items []PackItem) (BookRound, error) {
	if len(items) == 0 || len(items) > MaxTogether {
		return BookRound{}, problem(http.StatusBadRequest, "VALIDATION", "Choose between 1 and 50 orders.")
	}
	start := time.Now()
	out := BookRound{Orders: []BookResult{}, Left: []string{}}
	seen := map[string]bool{}
	var booked []string
	for _, it := range items {
		if seen[it.ID] {
			continue
		}
		seen[it.ID] = true
		// At least one order a round, so every round moves on.
		if out.Stopped != "" || ctx.Err() != nil || (len(out.Orders) > 0 && time.Since(start) > bookBudget) {
			out.Left = append(out.Left, it.ID)
			continue
		}
		r := BookResult{ID: it.ID}
		_, err := s.Book(ctx, a, it.ID, BookInput{Version: it.Version})
		var p *httpapi.Problem
		switch {
		case err == nil:
			r.Booked = true
			booked = append(booked, it.ID)
		case errors.As(err, &p):
			r.Code, r.Message = p.Code, p.Message
			if words, ok := stopsAll[p.Code]; ok {
				r.Message, out.Stopped = words, words
			}
		default:
			slog.WarnContext(ctx, "An order could not be booked with the others", "order_id", it.ID, "error", err)
			r.Code, r.Message = "NOT_BOOKED", "It could not be booked just now. Try it again."
		}
		out.Orders = append(out.Orders, r)
	}
	// Each order has its own audit row from Book; this one says they were booked together, and by whom.
	if len(booked) > 0 {
		if err := audit.Record(context.WithoutCancel(ctx), s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrdersBookedTogether, Entity: "order",
			After: map[string]any{"orders": booked, "booked": len(booked), "refused": len(out.Orders) - len(booked), "left": len(out.Left)}}); err != nil {
			slog.ErrorContext(ctx, "Orders booked together but the batch audit row was not written", "error", err)
		}
	}
	return out, nil
}

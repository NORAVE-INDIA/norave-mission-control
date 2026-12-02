package orders

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Batch day (13b-4c): the tracking numbers Shiprocket gives back, brought into Mission Control in one go. The person
// uploads Shiprocket's file or pastes lines of order number and tracking number; Mission Control shows what it
// matched and what not, and why, then dispatches the matched orders one by one, each as Dispatch on its page does.

// orderNumberRe finds a NORAVÉ order number in a cell or a line.
var orderNumberRe = regexp.MustCompile(`(?i)\bNRV-[0-9]{1,9}\b`)

// maxTrackingText is the most text one match takes: a Shiprocket report of a few hundred orders fits easily.
const maxTrackingText = 512 << 10

// TrackingMatch is one order the file or list names: its tracking number, and whether it can be dispatched, or why not.
type TrackingMatch struct {
	Number   string `json:"number"`
	ID       string `json:"id,omitempty"`
	Version  int    `json:"version,omitempty"`
	Tracking string `json:"tracking"`
	OK       bool   `json:"ok"`
	Message  string `json:"message,omitempty"`
}

// pair is an order number with the tracking number found beside it.
type pair struct{ number, tracking string }

// readPairs finds order and tracking numbers in Shiprocket's file (a header row naming an AWB column; the order
// column is the one whose cells hold order numbers) or in pasted lines ("NRV-1001 SR123456789", any separator).
func readPairs(text string) []pair {
	rows, err := csv.NewReader(strings.NewReader(text)).ReadAll()
	if err == nil && len(rows) > 1 {
		awb := -1
		for i, h := range rows[0] {
			if strings.Contains(strings.ToLower(h), "awb") {
				awb = i
				break
			}
		}
		if awb >= 0 {
			order := -1
			for _, r := range rows[1:] {
				for i, c := range r {
					if i != awb && orderNumberRe.MatchString(strings.TrimSpace(c)) {
						order = i
						break
					}
				}
				if order >= 0 {
					break
				}
			}
			var out []pair
			for _, r := range rows[1:] {
				if order < 0 || order >= len(r) || awb >= len(r) {
					continue
				}
				if n := orderNumberRe.FindString(r[order]); n != "" {
					out = append(out, pair{strings.ToUpper(n), strings.TrimSpace(r[awb])})
				}
			}
			return out
		}
	}
	var out []pair
	for _, line := range strings.Split(text, "\n") {
		n := orderNumberRe.FindString(line)
		if n == "" {
			continue
		}
		tracking := ""
		for _, f := range strings.FieldsFunc(line, func(r rune) bool { return r == ',' || r == ';' || r == '\t' || r == ' ' || r == '|' }) {
			if f = strings.Trim(f, `"'`); !strings.EqualFold(f, n) && trackingRe.MatchString(f) {
				tracking = f
				break
			}
		}
		out = append(out, pair{strings.ToUpper(n), tracking})
	}
	return out
}

// MatchTracking reads Shiprocket's file or pasted lines and answers, for each order named, its tracking number and
// whether it can be dispatched: in Packed, not a test order, a tracking number that looks right, used once in the
// text and on no other order. Nothing changes.
func (s *Service) MatchTracking(ctx context.Context, text string) ([]TrackingMatch, error) {
	if len(text) > maxTrackingText {
		return nil, problem(http.StatusRequestEntityTooLarge, "TOO_LARGE", "That is more than one batch. Split the file and try again.")
	}
	pairs := readPairs(text)
	if len(pairs) == 0 {
		return nil, problem(http.StatusUnprocessableEntity, "NOTHING_FOUND", "No order numbers were found. Upload Shiprocket's file, or paste one order number and its tracking number per line.")
	}
	if len(pairs) > MaxTogether {
		return nil, problem(http.StatusUnprocessableEntity, "TOO_MANY", fmt.Sprintf("That names %d orders. Dispatch up to %d at a time.", len(pairs), MaxTogether))
	}
	numbers := make([]string, 0, len(pairs))
	awbs := make([]string, 0, len(pairs))
	count := map[string]int{}
	for _, p := range pairs {
		numbers = append(numbers, p.number)
		if p.tracking != "" {
			awbs = append(awbs, strings.ToLower(p.tracking))
			count[strings.ToLower(p.tracking)]++
		}
	}
	found, err := s.q.OrdersByNumbers(ctx, numbers)
	if err != nil {
		return nil, fmt.Errorf("read the orders named: %w", err)
	}
	byNumber := map[string]int{}
	for i, o := range found {
		byNumber[strings.ToUpper(o.Number)] = i
	}
	taken, err := s.q.OrdersByTracking(ctx, awbs)
	if err != nil {
		return nil, fmt.Errorf("read tracking numbers in use: %w", err)
	}
	usedBy := map[string]string{}
	for _, t := range taken {
		usedBy[t.Awb] = t.Number
	}
	seen := map[string]bool{}
	out := make([]TrackingMatch, 0, len(pairs))
	for _, p := range pairs {
		m := TrackingMatch{Number: p.number, Tracking: p.tracking}
		i, ok := byNumber[p.number]
		switch {
		case seen[p.number]:
			m.Message = "Named twice. Each order is dispatched once."
		case !ok:
			m.Message = "No order with this number."
		case v(found[i].Status) != "packed":
			m.Message = "Not waiting in Packed."
		case v(found[i].IsTest):
			m.Message = "A test order. It never goes to the courier."
		case !trackingRe.MatchString(p.tracking):
			m.Message = "No tracking number beside it."
		case count[strings.ToLower(p.tracking)] > 1:
			m.Message = "This tracking number is named for more than one order."
		case usedBy[strings.ToLower(p.tracking)] != "":
			m.Message = "This tracking number is already on " + usedBy[strings.ToLower(p.tracking)] + "."
		default:
			m.OK, m.ID, m.Version = true, found[i].ID, int(v(found[i].Version))
		}
		seen[p.number] = true
		out = append(out, m)
	}
	return out, nil
}

// DispatchItem is one matched order to dispatch with Shiprocket: its id, the version seen and its tracking number.
type DispatchItem struct {
	ID       string `json:"id" validate:"max=40"`
	Version  int    `json:"version" validate:"min=1"`
	Tracking string `json:"tracking" validate:"max=80"`
}

// DispatchResult is what happened to one order: dispatched, or why not.
type DispatchResult struct {
	ID         string `json:"id"`
	Dispatched bool   `json:"dispatched"`
	Message    string `json:"message,omitempty"`
}

// ShiprocketCourier is the courier the batch dispatches with: Shiprocket books the courier underneath.
const ShiprocketCourier = "Shiprocket"

// DispatchMany dispatches the matched orders with Shiprocket, one by one, each exactly as Dispatch on its page does
// (the shopper emailed the tracking), so one refused order never stops the rest.
func (s *Service) DispatchMany(ctx context.Context, a Actor, items []DispatchItem) ([]DispatchResult, error) {
	if len(items) == 0 || len(items) > MaxTogether {
		return nil, problem(http.StatusBadRequest, "VALIDATION", "Choose between 1 and 50 orders.")
	}
	seen := map[string]bool{}
	out := make([]DispatchResult, 0, len(items))
	var sent []string
	for _, it := range items {
		if seen[it.ID] {
			continue
		}
		seen[it.ID] = true
		r := DispatchResult{ID: it.ID}
		if ctx.Err() != nil {
			r.Message = "There was not time to dispatch it. Try it again."
			out = append(out, r)
			continue
		}
		_, err := s.Ship(ctx, a, it.ID, ShipInput{Courier: ShiprocketCourier, Tracking: it.Tracking, Version: it.Version})
		var p *httpapi.Problem
		switch {
		case err == nil:
			r.Dispatched = true
			sent = append(sent, it.ID)
		case errors.As(err, &p):
			r.Message = p.Message
		default:
			slog.WarnContext(ctx, "An order could not be dispatched with the others", "order_id", it.ID, "error", err)
			r.Message = "It could not be dispatched just now. Try it again."
		}
		out = append(out, r)
	}
	if len(sent) > 0 {
		if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrdersDispatchedTogether, Entity: "order",
			After: map[string]any{"orders": sent, "dispatched": len(sent), "refused": len(out) - len(sent), "courier": ShiprocketCourier}}); err != nil {
			slog.ErrorContext(ctx, "Orders dispatched together but the batch audit row was not written", "error", err)
		}
	}
	return out, nil
}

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

// maxMatched is the most orders one match takes: a whole day's Shiprocket report. They are dispatched 50 at a time.
const maxMatched = 200

// dateRe is a date, which a tracking column or a pasted line can hold but a tracking number never is.
var dateRe = regexp.MustCompile(`^[0-9]{1,4}[-/][0-9]{1,2}[-/][0-9]{1,4}$`)

// looksLikeTracking is a courier tracking number: the shape the store takes, with a digit in it, and not a date.
func looksLikeTracking(s string) bool {
	return trackingRe.MatchString(s) && strings.ContainsAny(s, "0123456789") && !dateRe.MatchString(s)
}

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

// readPairs finds order and tracking numbers in Shiprocket's file (a header naming the AWB column, comma or tab
// separated; the order column is the one whose cells hold order numbers) or, failing that, in pasted lines
// ("NRV-1001 SR123456789", any separator, the tracking number looked for after the order number first).
func readPairs(text string) []pair {
	if out := filePairs(text); len(out) > 0 {
		return out
	}
	var out []pair
	for _, line := range strings.Split(text, "\n") {
		n := orderNumberRe.FindString(line)
		if n == "" {
			continue
		}
		fields := strings.FieldsFunc(line, func(r rune) bool { return r == ',' || r == ';' || r == '\t' || r == ' ' || r == '|' })
		at := 0
		for i, f := range fields {
			if strings.EqualFold(strings.Trim(f, `"'`), n) {
				at = i
				break
			}
		}
		tracking := ""
		for _, f := range append(append([]string{}, fields[at:]...), fields[:at]...) {
			if f = strings.Trim(f, `"'`); !strings.EqualFold(f, n) && looksLikeTracking(f) {
				tracking = f
				break
			}
		}
		out = append(out, pair{strings.ToUpper(n), tracking})
	}
	return out
}

// filePairs reads Shiprocket's file: the AWB column is the one named AWB, AWB Code or AWB Number (never an AWB date),
// and the order column the first whose cells hold order numbers. Nothing when it is not such a file.
func filePairs(text string) []pair {
	r := csv.NewReader(strings.NewReader(text))
	if first, _, _ := strings.Cut(text, "\n"); strings.Contains(first, "\t") && !strings.Contains(first, ",") {
		r.Comma = '\t'
	}
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil || len(rows) < 2 {
		return nil
	}
	awb := -1
	for i, h := range rows[0] {
		switch strings.ToLower(strings.Trim(strings.TrimSpace(h), "*")) {
		case "awb", "awb code", "awb number", "awb no", "awb no.":
			awb = i
		}
		if awb >= 0 {
			break
		}
	}
	if awb < 0 {
		return nil
	}
	order := -1
	for _, row := range rows[1:] {
		for i, c := range row {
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
	for _, row := range rows[1:] {
		if order < 0 || order >= len(row) || awb >= len(row) {
			continue
		}
		if n := orderNumberRe.FindString(row[order]); n != "" {
			out = append(out, pair{strings.ToUpper(n), strings.TrimSpace(row[awb])})
		}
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
	// A many-piece order is on several rows of Shiprocket's file with one tracking number: it counts once.
	var pairs []pair
	seenPair := map[pair]bool{}
	for _, p := range readPairs(text) {
		if !seenPair[p] {
			seenPair[p] = true
			pairs = append(pairs, p)
		}
	}
	if len(pairs) == 0 {
		return nil, problem(http.StatusUnprocessableEntity, "NOTHING_FOUND", "No order numbers were found. Upload Shiprocket's file, or paste one order number and its tracking number per line.")
	}
	if len(pairs) > maxMatched {
		return nil, problem(http.StatusUnprocessableEntity, "TOO_MANY", fmt.Sprintf("That names %d orders. Match up to %d at a time; split the file.", len(pairs), maxMatched))
	}
	numbers := make([]string, 0, len(pairs))
	awbs := make([]string, 0, len(pairs))
	// How many different orders each tracking number is named for: two orders can never share one.
	orders := map[string]map[string]bool{}
	for _, p := range pairs {
		numbers = append(numbers, p.number)
		if p.tracking != "" {
			t := strings.ToLower(p.tracking)
			awbs = append(awbs, t)
			if orders[t] == nil {
				orders[t] = map[string]bool{}
			}
			orders[t][p.number] = true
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
		case !looksLikeTracking(p.tracking):
			m.Message = "No tracking number beside it."
		case len(orders[strings.ToLower(p.tracking)]) > 1:
			m.Message = "This tracking number is named for more than one order."
		case usedBy[strings.ToLower(p.tracking)] != "" && !strings.EqualFold(usedBy[strings.ToLower(p.tracking)], p.number):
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
		// Checked again here, not only in the match: a test order never goes to the courier, whoever asks.
		if o, err := s.q.OrderGet(ctx, it.ID); err == nil && v(o.IsTest) {
			r.Message = "A test order. It never goes to the courier."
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
		// Written even when the time ran out: the orders went, so the batch is in the log.
		if err := audit.Record(context.WithoutCancel(ctx), s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrdersDispatchedTogether, Entity: "order",
			After: map[string]any{"orders": sent, "dispatched": len(sent), "refused": len(out) - len(sent), "courier": ShiprocketCourier}}); err != nil {
			slog.ErrorContext(ctx, "Orders dispatched together but the batch audit row was not written", "error", err)
		}
	}
	return out, nil
}

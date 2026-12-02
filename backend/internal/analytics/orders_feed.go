package analytics

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

// The order lines of the live feed (S9a-4b). They come from the store's own order history, written by its server,
// never from the browser. Money words come only for money.view.

// Moment is one change in an order's life, as the feed tells it.
type Moment struct {
	Number     string
	Test       bool
	To         string // the status the order moved to
	Actor      string // "mc:<id>", "shopper", "store"
	ActorName  string // the team member's name, when a Mission Control person did it
	Courier    string
	Method     string // how it was paid: upi, card, test...
	TotalPaise int64
}

// payMethods names the payment methods the way the order page does.
var payMethods = map[string]string{
	"test": "the simulator", "upi": "UPI", "card": "card", "netbanking": "netbanking", "wallet": "a wallet", "emi": "EMI", "paylater": "pay later",
}

// Text is the feed sentence: "NRV-1093 paid, ₹2,499 by UPI", "NRV-1093 dispatched with DTDC by Harman". ok is false
// for a status the feed does not tell.
func (m Moment) Text(money bool) (string, bool) {
	var what string
	switch m.To {
	case "paid":
		what = "paid"
		if money {
			what += ", " + catalog.FormatRupees(m.TotalPaise)
		}
		if p := payMethods[m.Method]; p != "" {
			what += " by " + p
		}
		return m.order() + " " + what, true
	case "packed":
		what = "packed"
	case "shipped":
		what = "dispatched"
		if c := strings.TrimSpace(m.Courier); c != "" {
			what += " with " + clip(c, 60)
		}
	case "delivered":
		what = "delivered"
	case "cancelled":
		what = "cancelled"
	case "returned":
		what = "marked as returned"
	default:
		return "", false
	}
	return m.order() + " " + what + m.by(), true
}

// order is the order's number, marked when it is a test.
func (m Moment) order() string {
	if m.Test {
		return "Test order " + m.Number
	}
	return m.Number
}

// by says who did it: a team member by name, the shopper, or the courier's own update. The store's own steps say
// nothing more.
func (m Moment) by() string {
	switch {
	case m.Actor == "mc:"+orders.CourierActor.ID:
		return ", as the courier reported"
	case m.ActorName != "":
		return " by " + m.ActorName
	case m.Actor == "shopper":
		return " by the shopper"
	case strings.HasPrefix(m.Actor, "mc:"):
		return " by a former team member"
	}
	return ""
}

// failedText is the line of a payment that did not go through, with the payment service's reason when it gave one.
func failedText(number string, test bool, reason string) string {
	out := "Payment for " + number + " failed"
	if test {
		out = "Payment for test order " + number + " failed"
	}
	if r := strings.TrimSpace(reason); r != "" {
		out += ": " + clip(strings.TrimRight(r, "."), 120)
	}
	return out
}

// orderLines reads the order moments and failed payments since a time, as feed lines.
func (s *Service) orderLines(ctx context.Context, since time.Time, money bool) ([]line, error) {
	moments, err := s.q.AnalyticsLiveOrders(ctx, since)
	if err != nil {
		return nil, fmt.Errorf("read live orders: %w", err)
	}
	failed, err := s.q.AnalyticsLiveFailedPayments(ctx, since)
	if err != nil {
		return nil, fmt.Errorf("read failed payments: %w", err)
	}
	out := make([]line, 0, len(moments)+len(failed))
	for _, r := range moments {
		m := Moment{Number: val(r.Number), Test: val(r.IsTest), To: val(r.ToStatus), Actor: val(r.Actor), ActorName: r.ActorName,
			Courier: r.Courier, Method: r.Method, TotalPaise: val(r.TotalPaise)}
		if text, ok := m.Text(money); ok {
			out = append(out, line{At: tm(r.CreatedAt), Text: text})
		}
	}
	for _, r := range failed {
		out = append(out, line{At: tm(r.UpdatedAt), Text: failedText(val(r.Number), val(r.IsTest), r.Reason)})
	}
	return out, nil
}

// newestFirst puts the shoppers' lines and the order lines in one list, newest on top, keeping at most n.
func newestFirst(lines []line, n int) []line {
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].At.After(lines[j].At) })
	if len(lines) > n {
		lines = lines[:n]
	}
	return lines
}

// val is a column's value, the zero value when it is null.
func val[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

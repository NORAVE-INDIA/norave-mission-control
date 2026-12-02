package orders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
)

// New order alerts (S9a-4d): an email to the team when an order is paid, sent once per order by the order_alerts
// job. Each person switches it in Account settings; until they choose, it is on for owners, admins and operations.
// The amount is written only for money.view (owners, admins, finance).

var alertZone = time.FixedZone("IST", 5*3600+30*60)

// alertsByDefault says whether a role gets order alerts before the person chooses. Keep in step with
// OrderAlertRecipients in db/queries/order_alerts.sql.
func alertsByDefault(role string) bool {
	return role == auth.RoleOwner || role == auth.RoleAdmin || role == auth.RoleOperations
}

// AlertSetting is a person's order alert switch: On is what they get now, Default what their role gets unasked,
// Money whether their alerts carry the amount.
type AlertSetting struct {
	On      bool `json:"on"`
	Default bool `json:"default"`
	Money   bool `json:"money"`
}

// Alerts reads a person's switch.
func (s *Service) Alerts(ctx context.Context, staffID string) (AlertSetting, error) {
	row, err := s.q.StaffOrderAlerts(ctx, staffID)
	if errors.Is(err, pgx.ErrNoRows) {
		return AlertSetting{}, problem(http.StatusNotFound, "NOT_FOUND", "Your account was not found.")
	}
	if err != nil {
		return AlertSetting{}, fmt.Errorf("read order alerts: %w", err)
	}
	def := alertsByDefault(row.Role)
	on := def
	if row.OrderAlerts != nil {
		on = *row.OrderAlerts
	}
	return AlertSetting{On: on, Default: def, Money: auth.Can(row.Role, auth.PermMoneyView)}, nil
}

// SetAlerts switches a person's own order alerts on or off, audited.
func (s *Service) SetAlerts(ctx context.Context, a Actor, on bool) (AlertSetting, error) {
	before, err := s.Alerts(ctx, a.ID)
	if err != nil {
		return AlertSetting{}, err
	}
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		n, err := q.SetStaffOrderAlerts(ctx, dbq.SetStaffOrderAlertsParams{ID: a.ID, OrderAlerts: on})
		if err != nil {
			return err
		}
		if n == 0 {
			return problem(http.StatusNotFound, "NOT_FOUND", "Your account was not found.")
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrderAlertsChanged, Entity: "staff", EntityID: a.ID,
			Before: map[string]any{"order_alerts": before.On}, After: map[string]any{"order_alerts": on}})
	})
	if err != nil {
		return AlertSetting{}, err
	}
	word := "off"
	if on {
		word = "on"
	}
	slog.InfoContext(ctx, fmt.Sprintf("Order alerts turned %s by %s", word, a.Name))
	before.On = on
	return before, nil
}

// AlertOrder is a paid order as its alert tells it.
type AlertOrder struct {
	ID, Number string
	Test       bool
	TotalPaise int64
	PaidAt     time.Time
	LeaveBy    string // YYYY-MM-DD, "" when unknown
	Pieces     []string
}

// SendAlerts emails every paid order not alerted yet to everyone whose switch is on, one email each. An order is
// claimed before sending, so it goes out once however many runs overlap; when no email of an order went out, the
// claim is let go and a later run tries again, for two hours after payment. The first run after this went live
// emails the orders of the two hours before it, never older ones. base is Mission Control's address.
func (s *Service) SendAlerts(ctx context.Context, sender mail.Sender, from, base string) (int, error) {
	if sender == nil {
		return 0, errors.New("email is not set up: add Gmail or Resend in Integrations")
	}
	due, err := s.q.OrderAlertsDue(ctx)
	if err != nil {
		return 0, fmt.Errorf("read paid orders: %w", err)
	}
	if len(due) == 0 {
		return 0, nil
	}
	people, err := s.q.OrderAlertRecipients(ctx)
	if err != nil {
		return 0, fmt.Errorf("read who gets order alerts: %w", err)
	}
	sent := 0
	var errs []error
	for _, r := range due {
		if ctx.Err() != nil {
			break // out of time: the rest wait for the next run
		}
		o := AlertOrder{ID: r.ID, Number: v(r.Number), Test: v(r.IsTest), TotalPaise: v(r.TotalPaise), PaidAt: r.PaidAt.Time, LeaveBy: r.LeaveBy}
		if n, err := s.q.ClaimOrderAlert(ctx, o.ID); err != nil || n == 0 {
			if err != nil {
				errs = append(errs, fmt.Errorf("claim the alert of %s: %w", o.Number, err))
			}
			continue // another run has it, or the next run tries again
		}
		lines, err := s.q.OrderAlertLines(ctx, o.ID)
		if err != nil {
			s.release(ctx, o)
			errs = append(errs, fmt.Errorf("read the pieces of %s: %w", o.Number, err))
			continue
		}
		for _, l := range lines {
			o.Pieces = append(o.Pieces, alertPiece(l))
		}
		ok := 0
		for _, p := range people {
			msg := AlertMessage(o, p.FullName, auth.Can(p.Role, auth.PermMoneyView), base)
			msg.From, msg.To = from, p.Email
			if _, err := sender.Send(ctx, msg); err != nil {
				slog.WarnContext(ctx, "Order alert not sent", "order", o.Number, "to", p.FullName, "error", err)
				continue
			}
			ok++
		}
		// shortcut: a person whose send failed while others got it is not tried again; fine for a team of a few,
		// keep who was sent to per person if alerts start going missing.
		if ok == 0 && len(people) > 0 {
			s.release(ctx, o)
			continue
		}
		if err := s.q.SetOrderAlertSent(ctx, dbq.SetOrderAlertSentParams{OrderID: o.ID, SentTo: int32(ok)}); err != nil { //nolint:gosec // a team of a few people
			slog.WarnContext(ctx, "Order alert sent but not counted", "order", o.Number, "error", err)
		}
		slog.InfoContext(ctx, fmt.Sprintf("Order alert for %s emailed to %d people", o.Number, ok))
		sent++
	}
	return sent, errors.Join(errs...)
}

// release lets a claimed alert go so a later run sends it, with its own time even when the run ran out of time.
func (s *Service) release(ctx context.Context, o AlertOrder) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.q.ReleaseOrderAlert(ctx, o.ID); err != nil {
		slog.WarnContext(ctx, "Order alert could not be let go for a retry", "order", o.Number, "error", err)
	}
}

// alertPiece is one line of the order: "2 of Classic Leather Belt in size 32, Brown".
func alertPiece(l dbq.OrderAlertLinesRow) string {
	out := v(l.ProductName)
	if size := v(l.Size); size != "" {
		out += " in size " + size
	}
	if colour := v(l.Colour); colour != "" {
		out += ", " + colour
	}
	if q := v(l.Quantity); q > 1 {
		out = fmt.Sprintf("%d of %s", q, out)
	}
	return out
}

// AlertMessage is the email of one paid order to one person, without From and To. The amount comes only with money.
func AlertMessage(o AlertOrder, name string, money bool, base string) mail.Message {
	kind := "New order"
	if o.Test {
		kind = "Test order"
	}
	title := "A new order is paid."
	if o.Test {
		title = "A test order is paid."
	}
	paid := o.Number + " was paid at " + o.PaidAt.In(alertZone).Format("3:04 PM") + " IST on " + o.PaidAt.In(alertZone).Format("2 Jan 2006")
	if money {
		paid += ", " + catalog.FormatRupees(o.TotalPaise)
	}
	lines := []string{paid + "."}
	if len(o.Pieces) > 0 {
		lines = append(lines, "In it: "+strings.Join(o.Pieces, "; ")+".")
	}
	if d, err := time.Parse(time.DateOnly, o.LeaveBy); err == nil {
		lines = append(lines, "It should leave us by "+d.Format("2 Jan 2006")+".")
	}
	if o.Test {
		lines = append(lines, "This is a test order: no real money was taken, and nothing needs to be sent.")
	}
	if first := strings.Fields(name); len(first) > 0 {
		title = strings.TrimSuffix(title, ".") + ", " + first[0] + "."
	}
	b := mail.Branded{
		Preheader: kind + " " + o.Number + " is paid.",
		Title:     title,
		Lines:     lines,
		Button:    "Open the order",
		URL:       strings.TrimRight(base, "/") + "/orders?open=" + o.ID,
		Footer:    "You get these emails because order alerts are on in Your account in Mission Control. Switch them off there at any time.",
	}
	html, err := b.HTML()
	if err != nil {
		html = ""
	}
	return mail.Message{Subject: kind + " " + o.Number, Text: b.Text(), HTML: html}
}

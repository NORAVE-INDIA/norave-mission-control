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

// WithTestShopperAlerts sends the team's alerts for orders from test addresses too; only the alert tests use it.
func (s *Service) WithTestShopperAlerts() *Service {
	s.alertTests = true
	return s
}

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
	Pieces     []AlertPiece
	// The sums, the code and how it was paid, and who it goes to: the first name and the town only.
	SubtotalPaise, ShippingPaise, DiscountPaise int64
	Code, PayMethod, Shopper, City              string
	// Gift (U7): no prices go in the box. The note itself stays on the order page, for those who may read it.
	Gift bool
}

// AlertPiece is one line of the order in the alert.
type AlertPiece struct {
	Name, Size, Colour string
	Quantity           int
	TotalPaise         int64
	Batch              int
	PieceNos           []int32
	Image              string // the photo's public address, "" when it has none
}

// WithMediaBase sets the public address of product photos, so the new order alert shows each piece's photo.
func (s *Service) WithMediaBase(base string) *Service {
	s.mediaBase = base
	return s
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
		o := AlertOrder{ID: r.ID, Number: v(r.Number), Test: v(r.IsTest), TotalPaise: v(r.TotalPaise), PaidAt: r.PaidAt.Time, LeaveBy: r.LeaveBy,
			SubtotalPaise: v(r.SubtotalPaise), ShippingPaise: v(r.ShippingPaise), DiscountPaise: v(r.DiscountPaise),
			Code: r.Code, PayMethod: r.PayMethod, Shopper: firstName(r.ShipName), City: r.ShipCity, Gift: r.Gift}
		if n, err := s.q.ClaimOrderAlert(ctx, o.ID); err != nil || n == 0 {
			if err != nil {
				errs = append(errs, fmt.Errorf("claim the alert of %s: %w", o.Number, err))
			}
			continue // another run has it, or the next run tries again
		}
		if mail.NoMailbox(r.ShopperEmail) && !s.alertTests {
			// A test's order (its shopper's address can never get email): claimed, so it is never due again, and told to no one.
			if err := s.q.SetOrderAlertSent(ctx, dbq.SetOrderAlertSentParams{OrderID: o.ID, SentTo: 0}); err != nil {
				slog.WarnContext(ctx, "Order alert of a test order not set aside", "order", o.Number, "error", err)
			}
			continue
		}
		lines, err := s.q.OrderAlertLines(ctx, o.ID)
		if err != nil {
			s.release(ctx, o)
			errs = append(errs, fmt.Errorf("read the pieces of %s: %w", o.Number, err))
			continue
		}
		for _, l := range lines {
			o.Pieces = append(o.Pieces, AlertPiece{Name: v(l.ProductName), Size: v(l.Size), Colour: v(l.Colour), Quantity: int(v(l.Quantity)),
				TotalPaise: v(l.LineTotalPaise), Batch: int(l.BatchNumber), PieceNos: l.PieceNos, Image: catalog.ImageURL(s.mediaBase, l.ImageVariants, alertPhotoWidth)})
		}
		ok := 0
		for _, p := range people {
			msg := AlertMessage(o, p.FullName, auth.Can(p.Role, auth.PermMoneyView), base)
			msg.From, msg.To = from, p.Email
			if _, err := sender.Send(ctx, msg); err != nil {
				if errors.Is(err, mail.ErrNoMailbox) {
					continue // a test account (qa.invalid): nothing to tell, nothing to warn about
				}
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

// alertPhotoWidth is the photo width asked for: twice the 64 the email shows, for sharp screens.
const alertPhotoWidth = 160

// alertSteps are the store's order page steps (store frontend ORDER_STEPS), so the team sees what the shopper sees.
var alertSteps = [...]string{"Confirmed", "Packed", "On its way", "Delivered"}

func firstName(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return ""
}

func twoDigit(n int) string { return fmt.Sprintf("%02d", n) }

// alertItem is one piece as the email shows it: "Size 32 · Brown · Qty 2", the pre-order batch and pieces, the amount
// only with money.
func alertItem(p AlertPiece, money bool) mail.Item {
	about := []string{}
	if p.Size != "" {
		about = append(about, "Size "+p.Size)
	}
	if p.Colour != "" {
		about = append(about, p.Colour)
	}
	about = append(about, fmt.Sprintf("Qty %d", max(p.Quantity, 1)))
	details := []string{strings.Join(about, " · ")}
	if p.Batch > 0 {
		line := "Pre-order, Batch " + twoDigit(p.Batch)
		if len(p.PieceNos) > 0 {
			nums := make([]string, 0, len(p.PieceNos))
			for _, n := range p.PieceNos {
				nums = append(nums, twoDigit(int(n)))
			}
			word := "piece "
			if len(nums) > 1 {
				word = "pieces "
			}
			line += ", " + word + strings.Join(nums, ", ")
		}
		details = append(details, line)
	}
	it := mail.Item{Image: p.Image, Name: p.Name, Details: details}
	if money {
		it.Amount = catalog.FormatRupees(p.TotalPaise)
	}
	return it
}

// AlertMessage is the email of one paid order to one person, without From and To: where the order is, as on the
// store's order page, each piece with its photo, size and quantity, then the facts. Amounts only with money.
func AlertMessage(o AlertOrder, name string, money bool, base string) mail.Message {
	kind, title := "New order", "A new order is paid."
	if o.Test {
		kind, title = "Test order", "A test order is paid."
	}
	if first := firstName(name); first != "" {
		title = strings.TrimSuffix(title, ".") + ", " + first + "."
	}
	paidAt := o.PaidAt.In(alertZone)
	lead := o.Number + " was paid at " + paidAt.Format("3:04 PM") + " IST on " + paidAt.Format("2 Jan 2006")
	if money {
		lead += ", " + catalog.FormatRupees(o.TotalPaise)
	}
	b := mail.Branded{
		Preheader: kind + " " + o.Number + " is paid.",
		Title:     title,
		Lines:     []string{lead + "."},
		Steps:     make([]mail.Step, len(alertSteps)),
		Button:    "Open the order",
		URL:       strings.TrimRight(base, "/") + "/orders?open=" + o.ID,
		Footer:    "You get these emails because order alerts are on in Your account in Mission Control. Switch them off there at any time.",
	}
	for i, l := range alertSteps {
		b.Steps[i].Label = l
	}
	b.Steps[0].When = paidAt.Format("2 Jan") // the time is in the line above; a short day fits a phone
	leaveBy, err := time.Parse(time.DateOnly, o.LeaveBy)
	if err == nil {
		b.Steps[1].When = "By " + leaveBy.Format("2 Jan")
	}
	for _, p := range o.Pieces {
		b.Items = append(b.Items, alertItem(p, money))
	}
	if money && len(o.Pieces) > 0 {
		b.Totals = append(b.Totals, mail.Fact{Label: "Pieces", Value: catalog.FormatRupees(o.SubtotalPaise)})
		if o.DiscountPaise > 0 {
			label := "Discount"
			if o.Code != "" {
				label = "Code " + o.Code
			}
			b.Totals = append(b.Totals, mail.Fact{Label: label, Value: "−" + catalog.FormatRupees(o.DiscountPaise)})
		}
		delivery := "Free"
		if o.ShippingPaise > 0 {
			delivery = catalog.FormatRupees(o.ShippingPaise)
		}
		b.Totals = append(b.Totals, mail.Fact{Label: "Delivery", Value: delivery}, mail.Fact{Label: "Total paid", Value: catalog.FormatRupees(o.TotalPaise)})
	}
	b.Facts = append(b.Facts, mail.Fact{Label: "Order", Value: o.Number})
	if m := exportMethod[o.PayMethod]; m != "" {
		b.Facts = append(b.Facts, mail.Fact{Label: "Paid by", Value: m})
	}
	if who := strings.Join(nonBlank(o.Shopper, o.City), ", "); who != "" {
		b.Facts = append(b.Facts, mail.Fact{Label: "Goes to", Value: who})
	}
	if err == nil {
		b.Facts = append(b.Facts, mail.Fact{Label: "Leaves us by", Value: leaveBy.Format("2 Jan 2006")})
	}
	if o.Gift {
		b.Facts = append(b.Facts, mail.Fact{Label: "Gift", Value: "No prices in the box"})
	}
	if o.Test {
		b.Badge = "Test order"
		b.Note = "This is a test order: no real money was taken, and nothing needs to be sent."
	}
	html, herr := b.HTML()
	if herr != nil {
		html = ""
	}
	return mail.Message{Subject: kind + " " + o.Number, Text: b.Text(), HTML: html}
}

func nonBlank(vals ...string) []string {
	out := vals[:0:0]
	for _, s := range vals {
		if strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

package orders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/shiprocket"
)

// The address check before dispatch (Phase 5a1). Checkout already refuses a phone that is not a mobile number, a pin
// code that is not six digits and a pin code of another state, so this looks for what checkout cannot: no courier
// reaching the pin code (asked of Shiprocket), an address with no house number or very short, and a made up phone.
// A person may say "It is right" (a village with no house numbers is real); that holds until the address changes.

// ShiprocketNow is the Shiprocket client of the API user saved in Integrations, or shiprocket.ErrNotSetUp.
type ShiprocketNow func(ctx context.Context) (*shiprocket.Client, error)

// WithShiprocket lets the service ask Shiprocket (5a1 the couriers for a pin code, 5a2 booking); without it only the
// address's own checks run and nothing is booked. bookReal allows bookings with the real Shiprocket (production).
func (s *Service) WithShiprocket(f ShiprocketNow, bookReal bool) *Service {
	s.ship, s.bookReal = f, bookReal
	return s
}

// The problem codes kept, and their words.
const (
	probNoCourier = "no_courier"
	probNoNumber  = "no_number"
	probShort     = "short"
	probPhone     = "phone"
)

var problemWords = map[string]string{
	probNoCourier: "No courier reaches this pin code.",
	probNoNumber:  "There is no house, flat or plot number.",
	probShort:     "The address is very short.",
	probPhone:     "The phone number looks made up.",
}

// checkWeightG is the weight the couriers are asked about before packing: one piece in its box.
const checkWeightG = 500

// AddressCheck is what the check found on the order's current address, for the order page.
type AddressCheck struct {
	Problems  []string   `json:"problems"` // in words
	CheckedAt time.Time  `json:"checked_at"`
	FineBy    string     `json:"fine_by,omitempty"`
	FineAt    *time.Time `json:"fine_at,omitempty"`
}

// localProblems is what the address shows on its own: no number anywhere, very short, a made up phone.
func localProblems(phone, line1, line2, landmark string) []string {
	var out []string
	text := line1 + " " + line2 + " " + landmark
	if !strings.ContainsFunc(text, unicode.IsDigit) {
		out = append(out, probNoNumber)
	}
	letters := 0
	for _, r := range line1 + line2 {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			letters++
		}
	}
	if letters < 10 {
		out = append(out, probShort)
	}
	if madeUpPhone(mobile(phone)) {
		out = append(out, probPhone)
	}
	return out
}

// madeUpPhone is ten digits all alike or counting up or down (9999999999, 6789012345, 9876543210).
func madeUpPhone(d string) bool {
	if len(d) != 10 {
		return false
	}
	step := (int(d[1]) - int(d[0]) + 10) % 10
	if step != 0 && step != 1 && step != 9 {
		return false
	}
	for i := 2; i < len(d); i++ {
		if (int(d[i])-int(d[i-1])+10)%10 != step {
			return false
		}
	}
	return true
}

// addressRow is the address one check reads.
type addressRow struct{ id, number, phone, line1, line2, landmark, pincode, key string }

// shiprocketNow is the Shiprocket client for one run of checks, or nil when it is not set up or cannot be read.
func (s *Service) shiprocketNow(ctx context.Context) *shiprocket.Client {
	if s.ship == nil {
		return nil
	}
	c, err := s.ship(ctx)
	if err != nil && !errors.Is(err, shiprocket.ErrNotSetUp) {
		slog.WarnContext(ctx, "The Shiprocket settings could not be read for the address check", "error", err)
	}
	return c
}

// checkAddress checks one order's address and keeps the result. With no client (Shiprocket not set up) or Shiprocket
// not answering, the couriers stay unasked and the worker asks again within the hour.
func (s *Service) checkAddress(ctx context.Context, c *shiprocket.Client, r addressRow) (flagged bool, err error) {
	problems := localProblems(r.phone, r.line1, r.line2, r.landmark)
	asked := false
	if c != nil {
		none, err := noCourier(ctx, c, r.pincode)
		if err != nil {
			slog.WarnContext(ctx, "Shiprocket could not say which couriers reach an order's pin code", "order", r.number, "error", err)
		} else {
			asked = true
			if none {
				problems = append([]string{probNoCourier}, problems...)
			}
		}
	}
	if problems == nil {
		problems = []string{}
	}
	if err := s.q.SaveAddressCheck(ctx, dbq.SaveAddressCheckParams{OrderID: r.id, AddressKey: r.key, Problems: problems, CouriersChecked: asked}); err != nil {
		return false, fmt.Errorf("save the address check of %s: %w", r.number, err)
	}
	if len(problems) > 0 {
		slog.InfoContext(ctx, fmt.Sprintf("Address of order %s needs a look before dispatch", r.number), "problems", strings.Join(problems, ", "))
	}
	return len(problems) > 0, nil
}

func noCourier(ctx context.Context, c *shiprocket.Client, pincode string) (bool, error) {
	p, err := c.Pickup(ctx)
	if err != nil {
		return false, err
	}
	list, err := c.Couriers(ctx, p.Pincode, pincode, checkWeightG)
	return len(list.List) == 0, err
}

// MaxChecksPerRun is how many addresses one worker run checks: each may ask Shiprocket once.
const MaxChecksPerRun = 50

// CheckAddresses checks the addresses of paid and packed orders not checked yet, changed since, or whose couriers
// could not be asked; the worker runs it every tick.
func (s *Service) CheckAddresses(ctx context.Context) (checked, flagged int, err error) {
	rows, err := s.q.AddressChecksDue(ctx, MaxChecksPerRun)
	if err != nil {
		return 0, 0, fmt.Errorf("read the addresses to check: %w", err)
	}
	var c *shiprocket.Client
	if len(rows) > 0 {
		c = s.shiprocketNow(ctx) // once per run: it reads the Vault
	}
	for _, r := range rows {
		if ctx.Err() != nil {
			break
		}
		f, err := s.checkAddress(ctx, c, addressRow{r.ID, r.Number, r.Phone, r.Line1, r.Line2, r.Landmark, r.Pincode, r.AddressKey})
		if err != nil {
			return checked, flagged, err
		}
		checked++
		if f {
			flagged++
		}
	}
	return checked, flagged, nil
}

// recheckAddress checks an order's address at once after it was changed. A failure is only logged: the worker's next
// run checks it anyway, since the address no longer matches its last check.
func (s *Service) recheckAddress(ctx context.Context, id string) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second) // the save already answered; never hold it up long
	defer cancel()
	r, err := s.q.AddressToCheck(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return
	}
	if err == nil {
		_, err = s.checkAddress(ctx, s.shiprocketNow(ctx), addressRow{r.ID, r.Number, r.Phone, r.Line1, r.Line2, r.Landmark, r.Pincode, r.AddressKey})
	}
	if err != nil {
		slog.WarnContext(ctx, "A changed address was not checked at once; the next run checks it", "order_id", id, "error", err)
	}
}

// addressCheckOf adds the check of the order's current address to its page, when it found something.
func (s *Service) addressCheckOf(ctx context.Context, d *Detail) error {
	c, err := s.q.OrderAddressCheck(ctx, d.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("order address check: %w", err)
	}
	if len(c.Problems) == 0 {
		return nil
	}
	out := &AddressCheck{Problems: make([]string, 0, len(c.Problems)), CheckedAt: c.CheckedAt.UTC(), FineAt: c.FineAt}
	for _, p := range c.Problems {
		if w, ok := problemWords[p]; ok {
			out.Problems = append(out.Problems, w)
		}
	}
	if c.FineByName != nil {
		out.FineBy = *c.FineByName
	}
	d.AddressCheck = out
	return nil
}

// MarkAddressFine is "It is right": the person says the flagged address is the right one, so it stops needing a look
// until it changes. Audited without the address, which is the shopper's.
func (s *Service) MarkAddressFine(ctx context.Context, a Actor, id string) error {
	if !uuidRe.MatchString(id) {
		return notFound()
	}
	var by *string
	if auth.IsUUID(a.ID) {
		by = &a.ID
	}
	r, err := s.q.MarkAddressFine(ctx, dbq.MarkAddressFineParams{OrderID: id, FineBy: by, FineByName: nameOf(a)})
	if errors.Is(err, pgx.ErrNoRows) {
		return problem(http.StatusConflict, "NOTHING_TO_MARK", "This address has nothing waiting on a look now. Open the order again to see it as it is.")
	}
	if err != nil {
		return fmt.Errorf("mark the address right: %w", err)
	}
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionAddressFine, Entity: "order", EntityID: id,
		After: map[string]any{"number": r.Number, "problems": r.Problems}}); err != nil {
		return err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Address of order %s marked right by %s", r.Number, a.Name))
	return nil
}

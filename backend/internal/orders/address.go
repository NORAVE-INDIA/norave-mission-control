package orders

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Change the delivery address before packing (step 13b-2b). Only a paid order still to pack: once packed, the sticker
// carries the old address. The checks are checkout's own (store internal/checkout/orders.go, AddressInput.clean), so a
// changed address is one the shopper could have typed; the store's function and column checks refuse the rest. The
// audit row keeps no address, since it is the shopper's personal detail; the order's timeline keeps the reason.

// AddressInput is the address form in the order.
type AddressInput struct {
	Name      string `json:"name" validate:"max=200"`
	Phone     string `json:"phone" validate:"max=30"`
	Line1     string `json:"line1" validate:"max=300"`
	Line2     string `json:"line2" validate:"max=300"`
	Landmark  string `json:"landmark" validate:"max=200"`
	City      string `json:"city" validate:"max=200"`
	StateCode string `json:"state_code" validate:"max=2"`
	Pincode   string `json:"pincode" validate:"max=10"`
	Note      string `json:"note" validate:"max=400"`
	Reason    string `json:"reason" validate:"max=1200"`
	Version   int    `json:"version" validate:"min=1"`
}

var (
	englishRe = regexp.MustCompile(`^[ -~]+$`)
	mobileRe  = regexp.MustCompile(`^[6-9][0-9]{9}$`)
	pincodeRe = regexp.MustCompile(`^[1-9][0-9]{5}$`)
)

// mobileOf turns a 10 digit mobile number as typed (spaces, dashes, +91 or a leading 0 allowed) into the +91 form kept.
func mobileOf(s string) (string, bool) {
	d := strings.NewReplacer(" ", "", "-", "", "+", "").Replace(s)
	switch {
	case len(d) == 12 && strings.HasPrefix(d, "91"):
		d = d[2:]
	case len(d) == 11 && strings.HasPrefix(d, "0"):
		d = d[1:]
	}
	if !mobileRe.MatchString(d) {
		return "", false
	}
	return "+91" + d, true
}

// Check is the form's check, for a preview made elsewhere (the chat tools).
func (in AddressInput) Check() error {
	if _, bad := in.clean(); len(bad) > 0 {
		return fieldProblem(bad)
	}
	return nil
}

// clean tidies the form and says what to fix per field, in the words checkout uses.
func (in AddressInput) clean() (AddressInput, map[string]string) {
	t := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	a := AddressInput{Name: t(in.Name), Line1: t(in.Line1), Line2: t(in.Line2), Landmark: t(in.Landmark), City: t(in.City),
		StateCode: strings.TrimSpace(in.StateCode), Pincode: strings.TrimSpace(in.Pincode), Note: t(in.Note),
		Reason: t(in.Reason), Version: in.Version}
	bad := map[string]string{}
	text := func(field, v string, max int, missing string) {
		switch {
		case v == "" && missing != "":
			bad[field] = missing
		case len(v) > max:
			bad[field] = fmt.Sprintf("Keep this under %d letters.", max)
		case v != "" && !englishRe.MatchString(v):
			bad[field] = "Write this in English letters."
		}
	}
	text("name", a.Name, 80, "Add the name for delivery.")
	text("line1", a.Line1, 120, "Add the house and street.")
	text("line2", a.Line2, 120, "")
	text("landmark", a.Landmark, 80, "")
	text("city", a.City, 60, "Add the city.")
	text("note", a.Note, 200, "")
	if p, ok := mobileOf(in.Phone); ok {
		a.Phone = p
	} else {
		bad["phone"] = "Add a 10 digit mobile number."
	}
	if !pincodeRe.MatchString(a.Pincode) {
		bad["pincode"] = "Add the 6 digit pincode."
	}
	// 97 (Other Territory) is for invoices only; checkout never offers it.
	if a.StateCode == "97" || !gst.KnownState(a.StateCode) {
		bad["state_code"] = "Choose the state."
	}
	if n := utf8.RuneCountInString(a.Reason); n < 3 || n > 300 {
		bad["reason"] = "Say why, in a few words."
	}
	return a, bad
}

// addressStates is the state list a delivery address may name: every GST state but 97, which is for invoices only.
func addressStates() []gst.State {
	return slices.DeleteFunc(gst.States(), func(st gst.State) bool { return st.Code == "97" })
}

// ChangeAddress changes the delivery address of an order still to pack, and asks the store to email the shopper.
func (s *Service) ChangeAddress(ctx context.Context, a Actor, id string, in AddressInput) (Moved, error) {
	addr, bad := in.clean()
	if len(bad) > 0 {
		return Moved{}, fieldProblem(bad)
	}
	o, err := s.read(ctx, id)
	if err != nil {
		return Moved{}, err
	}
	if v(o.Status) != "paid" {
		return Moved{}, problem(http.StatusConflict, "CANNOT_MOVE", "This order is "+statusWords[v(o.Status)]+". The address is changed only before packing.")
	}
	var version int32
	var notice string
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		var err error
		version, err = q.ChangeAddress(ctx, dbq.ChangeAddressParams{OrderID: id, Actor: actorOf(a), Name: addr.Name, Phone: addr.Phone,
			Line1: addr.Line1, Line2: addr.Line2, Landmark: addr.Landmark, City: addr.City, StateCode: addr.StateCode,
			Pincode: addr.Pincode, Note: addr.Note, Reason: addr.Reason, ExpectedVersion: int32(addr.Version)}) //nolint:gosec // a small version number
		if err != nil {
			return err
		}
		if notice, err = outbox.Enqueue(ctx, q, outbox.Event{Name: outbox.OrderAddress, Entity: outbox.EntityOrder, EntityID: id, Tags: []string{"orders"},
			DedupeKey: fmt.Sprintf("%s:%s:%d", outbox.OrderAddress, id, version), ActorID: a.ID}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionAddressChanged, Entity: "order", EntityID: id,
			Before: map[string]any{"number": v(o.Number)}, After: map[string]any{"number": v(o.Number), "reason": addr.Reason}})
	})
	if err != nil {
		return Moved{}, moveErr(err)
	}
	s.sendNow(ctx, notice)
	slog.InfoContext(ctx, fmt.Sprintf("Address of order %s changed by %s", v(o.Number), a.Name))
	s.recheckAddress(ctx, id) // the address check before dispatch (5a1), at once rather than at the next run
	return Moved{Status: "paid", Version: int(version)}, nil
}

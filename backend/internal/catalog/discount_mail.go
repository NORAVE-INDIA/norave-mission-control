package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
)

// CodeMailer emails a shopper the code just kept for them: to is their address, vals the email's details by name.
// app.go writes it from the published wording and sends it the way invoices go.
type CodeMailer func(ctx context.Context, to string, vals map[string]string) error

// WithCodeMailer sets how a shopper hears of a code kept for them; without it no email goes.
func (s *Service) WithCodeMailer(m CodeMailer) *Service {
	s.codeMail = m
	return s
}

// codeEmailMissed is what the screen says when the code is saved but its email did not go.
const codeEmailMissed = "The code is saved, but the email to them did not go. Let them know yourself."

// codeMailWait is the longest a save waits for its email, well inside the request's time, so a slow mail server never
// makes a saved code look unsaved (and a second tap say the code is taken).
const codeMailWait = 8 * time.Second

// codeDay is how dates read in a code's email, in IST.
var codeDay = time.FixedZone("IST", 5*3600+30*60)

// codeMailVals is what a code's email says: the shopper's first name, the code, what it takes off and its dates.
func codeMailVals(c DiscountCode, name string, now time.Time) map[string]string {
	offer := FormatRupees(c.Value*100) + " off"
	if c.Kind == "percent" {
		offer = strconv.FormatInt(c.Value, 10) + "% off"
	}
	if c.AppliesTo == "each" {
		offer = eachOffer(c.Targets)
	}
	if c.MinOrderRupees > 0 {
		offer += " a bag of " + FormatRupees(c.MinOrderRupees*100) + " or more"
	}
	if c.FirstOrderOnly {
		offer += " on your first order"
	}
	day := func(t *time.Time) string { return t.In(codeDay).Format("2 Jan 2006") }
	var dates string
	switch {
	case c.StartsAt != nil && c.StartsAt.After(now) && c.EndsAt != nil:
		dates = "It works from " + day(c.StartsAt) + " until " + day(c.EndsAt) + "."
	case c.StartsAt != nil && c.StartsAt.After(now):
		dates = "It works from " + day(c.StartsAt) + "."
	case c.EndsAt != nil:
		dates = "It works until " + day(c.EndsAt) + "."
	}
	first := strings.TrimSpace(name)
	if i := strings.IndexByte(first, ' '); i > 0 {
		first = first[:i]
	}
	if first == "" {
		first = "there"
	}
	return map[string]string{"customer_name": first, "code": c.Code, "offer": offer, "dates_line": dates}
}

// eachOffer is a code with its own saving on each product, as the shopper reads it: "₹300 off each Hat and 10% off
// Belt". Past four products it says how many more, so the line stays short.
func eachOffer(targets []CodeTarget) string {
	parts := make([]string, 0, min(len(targets), 4))
	for i, t := range targets {
		if i == 4 {
			parts[len(parts)-1] += fmt.Sprintf(", and a saving on %d more", len(targets)-4)
			break
		}
		if t.Kind == "percent" {
			parts = append(parts, strconv.FormatInt(t.Value, 10)+"% off "+t.ProductName)
		} else {
			parts = append(parts, FormatRupees(t.Value*100)+" off each "+t.ProductName)
		}
	}
	if len(parts) > 1 {
		return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
	}
	return strings.Join(parts, "")
}

// mailKeptCode emails the shopper a code was just kept for, after the save committed, and says on the code whether
// it went. Only a shopper new to the code hears of it, and only while it is switched on: a later edit sends nothing.
func (s *Service) mailKeptCode(ctx context.Context, actor Actor, c *DiscountCode, wasFor string) {
	p := c.ForPerson
	if s.codeMail == nil || p == nil || p.Gone || p.Email == "" || p.ID == wasFor || !c.Active {
		return
	}
	masked := mail.MaskEmail(p.Email)
	mctx, cancel := context.WithTimeout(ctx, codeMailWait)
	defer cancel()
	if err := s.codeMail(mctx, p.Email, codeMailVals(*c, p.Name, s.now())); err != nil {
		slog.WarnContext(ctx, "Kept code email did not go", "code", c.Code, "to", masked, "error", err)
		c.EmailProblem = codeEmailMissed
		return
	}
	c.EmailedTo = masked
	slog.InfoContext(ctx, "Kept code emailed to its shopper", "code", c.Code, "to", masked, "by", actor.Name)
	if err := record(ctx, s.q, actor, audit.ActionDiscountCodeEmailed, audit.EntityDiscount, c.ID, nil,
		map[string]any{"redeem_code": c.Code, "emailed_to": masked}); err != nil {
		slog.WarnContext(ctx, "Kept code email could not be written to the audit log", "code", c.Code, "error", err)
	}
}

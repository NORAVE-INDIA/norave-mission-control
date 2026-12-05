// Package seller keeps who NORAVE is on its invoices: legal and trade name, GSTIN, address, logo, signature and
// the invoice series (S6c). Every save is a new version; old versions never change, so an issued invoice can be
// printed again exactly as it was.
package seller

import (
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// Actor is the person behind a change.
type Actor struct{ ID, Name string }

// SignatureInfo describes the signature image of a version.
type SignatureInfo struct {
	ID     string `json:"id"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Method string `json:"method"` // drawn, typed or uploaded
}

// Profile is one version of the seller details.
type Profile struct {
	ID             string         `json:"id"`
	Version        int            `json:"version"`
	LegalName      string         `json:"legal_name"`
	TradeName      string         `json:"trade_name"`
	GSTIN          string         `json:"gstin"`
	StateCode      string         `json:"state_code"`
	StateName      string         `json:"state_name"`
	PAN            string         `json:"pan"`
	AddressLine1   string         `json:"address_line1"`
	AddressLine2   string         `json:"address_line2"`
	City           string         `json:"city"`
	Pincode        string         `json:"pincode"`
	Email          string         `json:"email"`
	Phone          string         `json:"phone"`
	LogoAssetID    *string        `json:"logo_asset_id"`
	LogoURL        *string        `json:"logo_url"`
	Signature      *SignatureInfo `json:"signature"`
	SignatoryName  string         `json:"signatory_name"`
	SignatoryTitle string         `json:"signatory_title"`
	SeriesPrefix   string         `json:"series_prefix"`
	Terms          string         `json:"terms"`
	Footer         string         `json:"footer"`
	CreatedByName  string         `json:"created_by_name"`
	CreatedAt      time.Time      `json:"created_at"`
}

// Version is one line of the history.
type Version struct {
	Version       int       `json:"version"`
	TradeName     string    `json:"trade_name"`
	GSTIN         string    `json:"gstin"`
	SeriesPrefix  string    `json:"series_prefix"`
	HasSignature  bool      `json:"has_signature"`
	CreatedByName string    `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
}

// Seller is the Seller and invoices page: the current details (nil before the first save), the next invoice
// number of the series this financial year, the state list, the history and the default words.
type Seller struct {
	Profile    *Profile     `json:"profile"`
	FY         string       `json:"fy"`
	NextNumber string       `json:"next_number"`
	States     []gst.State  `json:"states"`
	Versions   []Version    `json:"versions"`
	Defaults   DefaultWords `json:"defaults"`
}

// DefaultWords are the words the form offers to put back (Phase D, Db), each passing Clean's own checks
// (TestDefaultWordsPass). They say only what is true of every order: no legal promise a CA has not checked, and no
// brand name (papers take it from Brand and site).
type DefaultWords struct {
	Terms          string `json:"terms"`
	Footer         string `json:"footer"`
	SignatoryTitle string `json:"signatory_title"`
}

// Defaults are the seller details' default words.
var Defaults = DefaultWords{
	Terms: "Prices include GST.\n" +
		"Every piece is checked by hand before it leaves us.\n" +
		"Refunds follow the policy at norave.in/pages/refunds.",
	Footer:         "Thank you. Made in small batches and finished by hand.",
	SignatoryTitle: "Authorised signatory",
}

// Input is what the form saves.
type Input struct {
	LegalName      string  `json:"legal_name" validate:"max=400"`
	TradeName      string  `json:"trade_name" validate:"max=400"`
	GSTIN          string  `json:"gstin" validate:"max=40"`
	AddressLine1   string  `json:"address_line1" validate:"max=400"`
	AddressLine2   string  `json:"address_line2" validate:"max=400"`
	City           string  `json:"city" validate:"max=200"`
	Pincode        string  `json:"pincode" validate:"max=20"`
	Email          string  `json:"email" validate:"max=300"`
	Phone          string  `json:"phone" validate:"max=40"`
	LogoAssetID    *string `json:"logo_asset_id"`
	SignatureID    *string `json:"signature_id"`
	SignatoryName  string  `json:"signatory_name" validate:"max=300"`
	SignatoryTitle string  `json:"signatory_title" validate:"max=300"`
	SeriesPrefix   string  `json:"series_prefix" validate:"max=20"`
	Terms          string  `json:"terms" validate:"max=3000"`
	Footer         string  `json:"footer" validate:"max=1000"`
}

var (
	pincodeShape = regexp.MustCompile(`^[1-9][0-9]{5}$`)
	spaces       = regexp.MustCompile(`[ \t]+`)
)

// line tidies a one line field: trimmed, inner runs of spaces made one, no line breaks or control characters.
func line(s string) (string, bool) {
	s = strings.TrimSpace(spaces.ReplaceAllString(s, " "))
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	return s, true
}

// block tidies a multi line field: line breaks kept, other control characters refused.
func block(s string) (string, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	for _, r := range s {
		if (r < 0x20 && r != '\n') || r == 0x7f {
			return "", false
		}
	}
	return s, true
}

// digits keeps only the digits of a phone number, and drops a leading 91 or 0 from a full number.
func digits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := b.String()
	switch {
	case len(d) == 12 && strings.HasPrefix(d, "91"):
		return d[2:]
	case len(d) == 11 && strings.HasPrefix(d, "0"):
		return d[1:]
	}
	return d
}

// Clean checks and tidies the form. It returns the cleaned input, the checked GSTIN and plain messages per field.
func (in Input) Clean() (Input, gst.Registration, map[string]string) {
	bad := map[string]string{}
	out := in
	req := func(field, value, label string, max int) string {
		v, ok := line(value)
		switch {
		case !ok:
			bad[field] = "Use letters, numbers and punctuation only."
		case v == "":
			bad[field] = fmt.Sprintf("Enter the %s.", label)
		case utf8.RuneCountInString(v) > max:
			bad[field] = fmt.Sprintf("Keep it to %d characters.", max)
		}
		return v
	}
	opt := func(field, value string, max int) string {
		v, ok := line(value)
		if !ok {
			bad[field] = "Use letters, numbers and punctuation only."
		} else if utf8.RuneCountInString(v) > max {
			bad[field] = fmt.Sprintf("Keep it to %d characters.", max)
		}
		return v
	}
	out.LegalName = req("legal_name", in.LegalName, "legal name as on the GST certificate", 120)
	out.TradeName = req("trade_name", in.TradeName, "trade name", 120)
	out.AddressLine1 = req("address_line1", in.AddressLine1, "first line of the address", 120)
	out.AddressLine2 = opt("address_line2", in.AddressLine2, 120)
	out.City = req("city", in.City, "town or city", 60)
	out.SignatoryName = opt("signatory_name", in.SignatoryName, 80)
	out.SignatoryTitle = opt("signatory_title", in.SignatoryTitle, 60)
	if out.SignatoryTitle == "" {
		out.SignatoryTitle = Defaults.SignatoryTitle
	}
	g, err := gst.ParseGSTIN(in.GSTIN)
	if err != nil {
		bad["gstin"] = strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."
	}
	out.GSTIN = g.Number
	out.Pincode = strings.TrimSpace(in.Pincode)
	if !pincodeShape.MatchString(out.Pincode) {
		bad["pincode"] = "A PIN code has 6 digits and does not start with 0."
	}
	out.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if out.Email != "" {
		if a, err := mail.ParseAddress(out.Email); err != nil || a.Address != out.Email || len(out.Email) > 254 {
			bad["email"] = "Enter an email address like accounts@norave.com, or leave it empty."
		}
	}
	out.Phone = digits(in.Phone)
	if out.Phone != "" && len(out.Phone) != 10 {
		bad["phone"] = "Enter a 10 digit mobile number, or leave it empty."
	}
	out.SeriesPrefix = strings.ToUpper(strings.TrimSpace(in.SeriesPrefix))
	switch {
	case out.SeriesPrefix == "CN":
		bad["series_prefix"] = "CN is kept for credit notes. Use other letters, for example NRV."
	case !gst.ValidPrefix(out.SeriesPrefix):
		bad["series_prefix"] = "Use 2 to 4 capital letters, for example NRV."
	}
	var ok bool
	if out.Terms, ok = block(in.Terms); !ok || utf8.RuneCountInString(out.Terms) > 600 {
		bad["terms"] = "Keep the terms to 600 characters, without special characters."
	}
	if out.Footer, ok = line(in.Footer); !ok || utf8.RuneCountInString(out.Footer) > 200 {
		bad["footer"] = "Keep the footer to one line of 200 characters."
	}
	if in.SignatureID != nil && *in.SignatureID != "" && out.SignatoryName == "" {
		bad["signatory_name"] = "Enter the name of the person who signs."
	}
	return out, g, bad
}

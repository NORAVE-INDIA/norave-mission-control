// Package gst holds the plain rules of Indian GST that invoices need: state codes, the GSTIN check, the
// financial year and the invoice number format. Pure Go, no database, table tested.
package gst

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// gstinShape is two state digits, a PAN (five letters, four digits, a letter), the registration number for
// that PAN (1 to 9 or a letter), the letter Z, and a check character.
var gstinShape = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z]$`)

const checkChars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// checkChar works out the 15th character of a GSTIN from the first 14 (the published mod 36 method).
func checkChar(first14 string) byte {
	sum := 0
	for i := 0; i < 14; i++ {
		v := strings.IndexByte(checkChars, first14[i])
		f := 1
		if i%2 == 1 {
			f = 2
		}
		p := v * f
		sum += p/36 + p%36
	}
	return checkChars[(36-sum%36)%36]
}

// Registration is a checked GST number (GSTIN) with what it tells about the business.
type Registration struct {
	Number    string // 15 characters, upper case
	StateCode string // the first two digits, for example 03
	PAN       string // characters 3 to 12
}

// ParseGSTIN checks a GST number: its shape, its state code and its check character. Spaces are removed and
// letters made upper case first. The message says plainly what is wrong.
func ParseGSTIN(raw string) (Registration, error) {
	n := strings.ToUpper(strings.Join(strings.Fields(raw), ""))
	switch {
	case len(n) != 15:
		return Registration{}, fmt.Errorf("a GSTIN has 15 characters, this one has %d", len(n))
	case !gstinShape.MatchString(n):
		return Registration{}, fmt.Errorf("this does not look like a GSTIN, check it against the certificate")
	case !KnownState(n[:2]):
		return Registration{}, fmt.Errorf("the first two digits are not a GST state code")
	case checkChar(n[:14]) != n[14]:
		return Registration{}, fmt.Errorf("the last character does not match, one character is probably mistyped")
	}
	return Registration{Number: n, StateCode: n[:2], PAN: n[2:12]}, nil
}

// IST is Indian Standard Time, the clock invoices are dated in.
var IST = time.FixedZone("IST", 5*60*60+30*60)

// FinancialYear is the year label of an invoice date, April to March in IST, for example "26-27" for any day
// from 1 April 2026 to 31 March 2027.
func FinancialYear(t time.Time) string {
	d := t.In(IST)
	start := d.Year()
	if d.Month() < time.April {
		start--
	}
	return fmt.Sprintf("%02d-%02d", start%100, (start+1)%100)
}

// MaxInvoiceNumberLen is the longest invoice number GST allows.
const MaxInvoiceNumberLen = 16

// InvoiceNumber writes a number in the series, for example NRV/26-27/00001. A prefix of up to four letters
// keeps it within 16 characters.
func InvoiceNumber(prefix, fy string, n int) string {
	return fmt.Sprintf("%s/%s/%05d", prefix, fy, n)
}

// prefixShape is two to four capital letters.
var prefixShape = regexp.MustCompile(`^[A-Z]{2,4}$`)

// ValidPrefix reports whether a series prefix is two to four capital letters.
func ValidPrefix(p string) bool { return prefixShape.MatchString(p) && p != "CN" }

// CN is kept for credit notes' own series (13b-3d), so an invoice series never shares their counter.

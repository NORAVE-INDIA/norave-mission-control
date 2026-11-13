package invoice

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

var (
	pincodeShape   = regexp.MustCompile(`^[1-9][0-9]{5}$`)
	hsnShape       = regexp.MustCompile(`^[0-9]{4}([0-9]{2}([0-9]{2})?)?$`)
	referenceShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9/-]*$`)
	amazonOrder    = regexp.MustCompile(`^[0-9]{3}-[0-9]{7}-[0-9]{7}$`)
	emailShape     = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	skuShape       = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{1,39}$`)
)

// line tidies one line of text: trimmed, inner runs of spaces made one.
func line(s string) string { return strings.Join(strings.Fields(s), " ") }

// block tidies text that may have line breaks: each line trimmed, empty lines at the ends dropped.
func block(s string) string {
	parts := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

// Phone keeps the 10 digits of an Indian mobile number: spaces and dashes go, and so does a leading +91, 91 or 0.
func Phone(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := b.String()
	switch {
	case len(d) == 12 && strings.HasPrefix(d, "91"):
		d = d[2:]
	case len(d) == 11 && strings.HasPrefix(d, "0"):
		d = d[1:]
	}
	return d
}

func tooLong(s string, n int) bool { return utf8.RuneCountInString(s) > n }

// Clean tidies the form and checks the shape of everything filled in. A draft may leave fields empty; what an
// issued invoice needs is checked by Missing. Field errors are keyed like the form ("lines.2.hsn").
func (in Input) Clean() (Input, map[string]string) {
	bad := map[string]string{}
	in.Source = strings.TrimSpace(in.Source)
	if in.Source == "" {
		in.Source = SourceBlank
	}
	in.Reference = strings.TrimSpace(in.Reference)
	switch in.Source {
	case SourceBlank, SourceProduct:
		in.Reference = ""
	case SourceOrder:
		if in.Reference == "" {
			bad["reference"] = "Type the order number."
		} else if len(in.Reference) > 40 || !referenceShape.MatchString(in.Reference) {
			bad["reference"] = "Use letters, digits, dashes and slashes, up to 40."
		}
	case SourceAmazonOrder:
		if !amazonOrder.MatchString(in.Reference) {
			bad["reference"] = "An Amazon order number looks like 402-1234567-1234567."
		}
	default:
		bad["source"] = "Start from blank, products or an order."
	}

	in.InvoiceDate = strings.TrimSpace(in.InvoiceDate)
	if in.InvoiceDate != "" {
		if _, err := time.Parse(time.DateOnly, in.InvoiceDate); err != nil {
			bad["invoice_date"] = "Pick a date."
		}
	}

	in.BuyerName = line(in.BuyerName)
	if tooLong(in.BuyerName, 120) {
		bad["buyer_name"] = "Keep the name to 120 characters."
	}
	in.BuyerGSTIN = strings.ToUpper(strings.Join(strings.Fields(in.BuyerGSTIN), ""))
	if in.BuyerGSTIN != "" {
		if reg, err := gst.ParseGSTIN(in.BuyerGSTIN); err != nil {
			bad["buyer_gstin"] = strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."
		} else {
			in.BuyerGSTIN = reg.Number
		}
	}
	in.BuyerPhone = Phone(in.BuyerPhone)
	if in.BuyerPhone != "" && len(in.BuyerPhone) != 10 {
		bad["buyer_phone"] = "Enter a 10 digit mobile number."
	}
	in.BuyerEmail = strings.ToLower(strings.TrimSpace(in.BuyerEmail))
	if in.BuyerEmail != "" && (len(in.BuyerEmail) > 254 || !emailShape.MatchString(in.BuyerEmail)) {
		bad["buyer_email"] = "Enter an email address like name@example.com."
	}

	address := func(prefix string, l1, l2, city, pin, state *string) {
		*l1, *l2, *city = line(*l1), line(*l2), line(*city)
		*pin, *state = strings.TrimSpace(*pin), strings.TrimSpace(*state)
		if tooLong(*l1, 120) {
			bad[prefix+"_line1"] = "Keep each address line to 120 characters."
		}
		if tooLong(*l2, 120) {
			bad[prefix+"_line2"] = "Keep each address line to 120 characters."
		}
		if tooLong(*city, 60) {
			bad[prefix+"_city"] = "Keep the city to 60 characters."
		}
		if *pin != "" && !pincodeShape.MatchString(*pin) {
			bad[prefix+"_pincode"] = "A PIN code has 6 digits."
		}
		if *state != "" && !gst.KnownState(*state) {
			bad[prefix+"_state"] = "Choose the state."
		}
	}
	address("bill", &in.BillLine1, &in.BillLine2, &in.BillCity, &in.BillPincode, &in.BillState)
	in.ShipName = line(in.ShipName)
	if in.ShipSame {
		in.ShipName, in.ShipLine1, in.ShipLine2, in.ShipCity, in.ShipPincode, in.ShipState = "", "", "", "", "", ""
	} else {
		if tooLong(in.ShipName, 120) {
			bad["ship_name"] = "Keep the name to 120 characters."
		}
		address("ship", &in.ShipLine1, &in.ShipLine2, &in.ShipCity, &in.ShipPincode, &in.ShipState)
	}
	in.Notes = block(in.Notes)
	if tooLong(in.Notes, 300) {
		bad["notes"] = "Keep the note to 300 characters."
	}

	if len(in.Lines) > MaxLines {
		bad["lines"] = fmt.Sprintf("An invoice holds up to %d lines.", MaxLines)
		return in, bad
	}
	for i := range in.Lines {
		cleanLine(&in.Lines[i], fmt.Sprintf("lines.%d.", i), bad)
	}
	return in, bad
}

func cleanLine(l *LineInput, key string, bad map[string]string) {
	l.Description = line(l.Description)
	l.HSN = strings.TrimSpace(l.HSN)
	l.SKU = strings.ToUpper(strings.TrimSpace(l.SKU))
	l.Unit = strings.ToUpper(strings.TrimSpace(l.Unit))
	if l.Unit == "" {
		l.Unit = "NOS"
	}
	for _, id := range []**string{&l.ProductID, &l.VariantID} {
		if *id != nil && strings.TrimSpace(**id) == "" {
			*id = nil
		}
		if *id != nil && !auth.IsUUID(**id) {
			bad[key+"description"] = "Choose the product again."
		}
	}
	switch {
	case l.Description == "":
		bad[key+"description"] = "Say what was sold."
	case tooLong(l.Description, 200):
		bad[key+"description"] = "Keep the description to 200 characters."
	}
	if l.SKU != "" && !skuShape.MatchString(l.SKU) {
		bad[key+"sku"] = "Use capital letters, digits and dashes."
	}
	if !hsnShape.MatchString(l.HSN) {
		bad[key+"hsn"] = "An HSN code has 4, 6 or 8 digits."
	}
	if !units[l.Unit] {
		bad[key+"unit"] = "Choose pieces, pairs or sets."
	}
	if l.Quantity < 1 || l.Quantity > gst.MaxQuantity {
		bad[key+"quantity"] = "Enter a quantity from 1 to 10,000."
	}
	if l.PricePaise <= 0 || l.PricePaise > gst.MaxPricePaise {
		bad[key+"price_paise"] = "Enter a price above zero, up to ₹10,00,000."
	}
	if l.DiscountPaise < 0 || (l.Quantity > 0 && l.PricePaise > 0 && l.DiscountPaise > l.PricePaise*int64(l.Quantity)) {
		bad[key+"discount_paise"] = "The discount cannot be more than the line."
	}
	if !gst.ValidRate(l.RateBP) {
		bad[key+"rate_bp"] = "Choose the GST rate."
	}
	if (l.OverRateBP == nil) != (l.BandLimitPaise == nil) ||
		(l.OverRateBP != nil && (!gst.ValidRate(*l.OverRateBP) || *l.BandLimitPaise <= 0 || *l.BandLimitPaise > gst.MaxPricePaise)) {
		bad[key+"rate_bp"] = "The price limit and the higher rate go together."
	}
}

// Missing lists what an issued invoice needs and the form does not have yet, by field.
func (in Input) Missing() map[string]string {
	miss := map[string]string{}
	if in.BuyerName == "" {
		miss["buyer_name"] = "Add the buyer's name."
	}
	if in.BillLine1 == "" {
		miss["bill_line1"] = "Add the billing address."
	}
	if in.BillCity == "" {
		miss["bill_city"] = "Add the city."
	}
	if in.BillPincode == "" {
		miss["bill_pincode"] = "Add the PIN code."
	}
	if in.BillState == "" {
		miss["bill_state"] = "Choose the state."
	}
	if !in.ShipSame {
		if in.ShipLine1 == "" {
			miss["ship_line1"] = "Add the delivery address."
		}
		if in.ShipCity == "" {
			miss["ship_city"] = "Add the city."
		}
		if in.ShipPincode == "" {
			miss["ship_pincode"] = "Add the PIN code."
		}
		if in.ShipState == "" {
			miss["ship_state"] = "Choose the state."
		}
	}
	if len(in.Lines) == 0 {
		miss["lines"] = "Add at least one line."
	}
	return miss
}

// engineLines turns the form lines into what the GST engine reads.
func engineLines(lines []LineInput) []gst.Line {
	out := make([]gst.Line, len(lines))
	for i, l := range lines {
		out[i] = gst.Line{PricePaise: l.PricePaise, Quantity: l.Quantity, DiscountPaise: l.DiscountPaise,
			Rate: gst.RateRule{BaseBP: l.RateBP, OverBP: l.OverRateBP, BandLimitPaise: l.BandLimitPaise}}
	}
	return out
}

// likeEscape makes text safe inside an ILIKE pattern: % and _ match only themselves.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

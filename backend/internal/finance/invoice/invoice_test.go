package invoice

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func ist(y int, m time.Month, d, h, min int) time.Time {
	return time.Date(y, m, d, h, min, 0, 0, gst.IST)
}

func goodLine() LineInput {
	return LineInput{Description: "Ranch Felt Hat, size M", HSN: "6505", Quantity: 1, Unit: "nos", PricePaise: 249900, RateBP: 500, SKU: " nrv-hat-m "}
}

func goodInput() Input {
	return Input{Source: "blank", BuyerName: "  Test   Buyer ", BuyerPhone: "+91 98765 43210", BuyerEmail: " Buyer@Example.com ",
		BillLine1: "12 Main Road", BillCity: "Test City", BillPincode: "110001", BillState: "07", ShipSame: true, Lines: []LineInput{goodLine()}}
}

func TestCleanTidies(t *testing.T) {
	in, bad := goodInput().Clean()
	if len(bad) != 0 {
		t.Fatalf("unexpected errors: %v", bad)
	}
	if in.BuyerName != "Test Buyer" || in.BuyerPhone != "9876543210" || in.BuyerEmail != "buyer@example.com" {
		t.Errorf("buyer not tidied: %+v", in)
	}
	if in.Lines[0].Unit != "NOS" || in.Lines[0].SKU != "NRV-HAT-M" {
		t.Errorf("line not tidied: %+v", in.Lines[0])
	}
	if in.PlaceOfSupply() != "07" {
		t.Errorf("place of supply = %q", in.PlaceOfSupply())
	}
	other := goodInput()
	other.ShipSame, other.ShipLine1, other.ShipCity, other.ShipPincode, other.ShipState = false, "1 Road", "City", "400001", "27"
	if got, _ := other.Clean(); got.PlaceOfSupply() != "27" {
		t.Errorf("delivery state should be the place of supply, got %q", got.PlaceOfSupply())
	}
	same := goodInput()
	same.ShipLine1, same.ShipState = "left over", "27"
	if got, _ := same.Clean(); got.ShipLine1 != "" || got.ShipState != "" {
		t.Errorf("a delivery address marked the same should be cleared: %+v", got)
	}
	blank := goodInput()
	blank.Reference = "should go"
	if got, _ := blank.Clean(); got.Reference != "" {
		t.Errorf("a blank invoice keeps no reference, got %q", got.Reference)
	}
}

func TestCleanRefuses(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(*Input)
		field string
	}{
		{"unknown start", func(in *Input) { in.Source = "magic" }, "source"},
		{"order without number", func(in *Input) { in.Source = SourceOrder }, "reference"},
		{"order number with spaces", func(in *Input) { in.Source, in.Reference = SourceOrder, "NRV 12" }, "reference"},
		{"amazon order wrong shape", func(in *Input) { in.Source, in.Reference = SourceAmazonOrder, "12345" }, "reference"},
		{"bad date", func(in *Input) { in.InvoiceDate = "13/11/2026" }, "invoice_date"},
		{"bad buyer GSTIN", func(in *Input) { in.BuyerGSTIN = "27AAPFU0939F1ZX" }, "buyer_gstin"},
		{"short phone", func(in *Input) { in.BuyerPhone = "98765" }, "buyer_phone"},
		{"bad email", func(in *Input) { in.BuyerEmail = "not an email" }, "buyer_email"},
		{"bad PIN code", func(in *Input) { in.BillPincode = "012345" }, "bill_pincode"},
		{"unknown state", func(in *Input) { in.BillState = "99" }, "bill_state"},
		{"bad delivery PIN", func(in *Input) { in.ShipSame, in.ShipPincode = false, "12" }, "ship_pincode"},
		{"long note", func(in *Input) { in.Notes = strings.Repeat("a", 301) }, "notes"},
		{"line without description", func(in *Input) { in.Lines[0].Description = " " }, "lines.0.description"},
		{"line bad HSN", func(in *Input) { in.Lines[0].HSN = "65" }, "lines.0.hsn"},
		{"line bad unit", func(in *Input) { in.Lines[0].Unit = "KG" }, "lines.0.unit"},
		{"line no quantity", func(in *Input) { in.Lines[0].Quantity = 0 }, "lines.0.quantity"},
		{"line no price", func(in *Input) { in.Lines[0].PricePaise = 0 }, "lines.0.price_paise"},
		{"line discount too big", func(in *Input) { in.Lines[0].DiscountPaise = 249901 }, "lines.0.discount_paise"},
		{"line bad rate", func(in *Input) { in.Lines[0].RateBP = 700 }, "lines.0.rate_bp"},
		{"line half a band", func(in *Input) { v := 1800; in.Lines[0].OverRateBP = &v }, "lines.0.rate_bp"},
		{"line bad product id", func(in *Input) { v := "nope"; in.Lines[0].ProductID = &v }, "lines.0.description"},
		{"line bad SKU", func(in *Input) { in.Lines[0].SKU = "a b" }, "lines.0.sku"},
		{"too many lines", func(in *Input) {
			for len(in.Lines) <= MaxLines {
				in.Lines = append(in.Lines, goodLine())
			}
		}, "lines"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := goodInput()
			tt.edit(&in)
			_, bad := in.Clean()
			if bad[tt.field] == "" {
				t.Fatalf("want an error on %s, got %v", tt.field, bad)
			}
		})
	}
	ok := goodInput()
	ok.Source, ok.Reference = SourceAmazonOrder, "402-1234567-1234567"
	if _, bad := ok.Clean(); len(bad) != 0 {
		t.Errorf("a real Amazon order number should pass: %v", bad)
	}
}

func TestMissing(t *testing.T) {
	if m := goodInput().Missing(); len(m) != 0 {
		t.Errorf("a full form misses nothing, got %v", m)
	}
	empty := Input{ShipSame: false}
	m := empty.Missing()
	for _, f := range []string{"buyer_name", "bill_line1", "bill_city", "bill_pincode", "bill_state", "ship_line1", "ship_city", "ship_pincode", "ship_state", "lines"} {
		if m[f] == "" {
			t.Errorf("%s should be missing", f)
		}
	}
}

func TestPhone(t *testing.T) {
	for in, want := range map[string]string{"98765 43210": "9876543210", "+91-98765-43210": "9876543210", "09876543210": "9876543210", "919876543210": "9876543210", "123": "123", "": ""} {
		if got := Phone(in); got != want {
			t.Errorf("Phone(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDateRules(t *testing.T) {
	now := ist(2026, time.November, 13, 10, 0)
	last := ist(2026, time.November, 10, 12, 0)
	tests := []struct {
		name, picked string
		now, last    time.Time
		want         string // the date printed
		bad          bool
	}{
		{"today when none picked", "", now, last, "2026-11-13", false},
		{"the last date is allowed", "2026-11-10", now, last, "2026-11-10", false},
		{"before the last invoice", "2026-11-09", now, last, "2026-11-09", true},
		{"tomorrow", "2026-11-14", now, last, "2026-11-14", true},
		{"last financial year", "2026-03-31", now, time.Time{}, "2026-03-31", true},
		{"first day of the year", "2026-04-01", now, time.Time{}, "2026-04-01", false},
		{"11:30 PM on 31 March is still the old year", "", ist(2027, time.March, 31, 23, 30), time.Time{}, "2027-03-31", false},
		{"12:05 AM on 1 April is the new year", "", ist(2027, time.April, 1, 0, 5), time.Time{}, "2027-04-01", false},
		{"on 1 April, 31 March belongs to last year", "2027-03-31", ist(2027, time.April, 1, 0, 5), time.Time{}, "2027-03-31", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, msg := dateRules(tt.picked, tt.now, tt.last)
			if got := d.Format(time.DateOnly); got != tt.want {
				t.Errorf("date = %s, want %s", got, tt.want)
			}
			if (msg != "") != tt.bad {
				t.Errorf("message = %q, want refused %v", msg, tt.bad)
			}
		})
	}
	// The year of the number follows the clock in IST, not the server's time zone.
	if fy := gst.FinancialYear(ist(2027, time.March, 31, 23, 30)); fy != "26-27" {
		t.Errorf("31 March 11:30 PM IST is in %s", fy)
	}
	if fy := gst.FinancialYear(ist(2027, time.April, 1, 0, 5)); fy != "27-28" {
		t.Errorf("1 April 12:05 AM IST is in %s", fy)
	}
}

func TestPreviewWithoutAddress(t *testing.T) {
	in, _ := goodInput().Clean()
	in.BillState = ""
	p, err := preview(in, "03", in.PlaceOfSupply())
	if err != nil {
		t.Fatal(err)
	}
	if p.Interstate || p.Totals.CGSTPaise == 0 {
		t.Errorf("with no address yet the tax should show as inside the home state: %+v", p)
	}
	if p.AmountWords != "Rupees Two Thousand Four Hundred Ninety Nine Only" {
		t.Errorf("words = %q", p.AmountWords)
	}
}

func TestLikeEscape(t *testing.T) {
	if got := likeEscape(`50%_off\`); got != `50\%\_off\\` {
		t.Errorf("likeEscape = %q", got)
	}
}

func TestMaskEmail(t *testing.T) {
	for in, want := range map[string]string{"harpreet@gmail.com": "h***@gmail.com", "a@b.co": "a***@b.co", "nope": "***", "@x.com": "***"} {
		if got := MaskEmail(in); got != want {
			t.Errorf("MaskEmail(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEmailValues(t *testing.T) {
	row := dbq.FinanceInvoice{BuyerName: "  Test <Buyer>  ", TotalPaise: 249900, InvoiceDate: dateOf("2026-11-13")}
	v := emailValues(Seller{TradeName: "NORAVE", Email: "shop@example.com"}, row, PDF{Number: "NRV/26-27/00001"})
	want := map[string]string{
		"customer_name": "Test <Buyer>", "invoice_number": "NRV/26-27/00001", "invoice_date": "13 Nov 2026", "total": "₹2,499",
		"brand": "NORAVE", "reply_line": "If anything on it looks wrong, reply to this email.",
	}
	for k, w := range want {
		if v[k] != w {
			t.Errorf("%s = %q, want %q", k, v[k], w)
		}
	}
	// No seller email: no reply note. No names at all: the brand falls back to NORAVE and the name stays empty.
	v = emailValues(Seller{}, dbq.FinanceInvoice{}, PDF{Number: "N/1"})
	if v["reply_line"] != "" || v["brand"] != "NORAVE" || v["customer_name"] != "" {
		t.Errorf("empty seller: %v", v)
	}
}

func TestMessageUsesTheTemplate(t *testing.T) {
	row := dbq.FinanceInvoice{BuyerName: "Test", TotalPaise: 249900, InvoiceDate: dateOf("2026-11-13")}
	pdf := PDF{Number: "NRV/26-27/00001", FileName: "NRV-26-27-00001.pdf", Bytes: []byte("%PDF")}
	var gotKind string
	var gotVals map[string]string
	var gotInfo TemplateInfo
	s := (&Service{}).WithTemplate(func(_ context.Context, kind string, vals map[string]string, info TemplateInfo) (string, string, string, error) {
		gotKind, gotVals, gotInfo = kind, vals, info
		return "S " + vals["invoice_number"], "<p>H</p>", "T", nil
	})
	m := s.message(context.Background(), "NORAVE <a@example.com>", "b@example.com", Seller{TradeName: "NORAVE", Email: "shop@example.com"}, row, pdf)
	if m.Subject != "S NRV/26-27/00001" || m.HTML != "<p>H</p>" || m.Text != "T" || m.ReplyTo != "shop@example.com" || m.To != "b@example.com" || m.Attachments[0].FileName != "NRV-26-27-00001.pdf" {
		t.Fatalf("message: %+v", m)
	}
	if gotKind != "invoice" || gotVals["total"] != "₹2,499" || gotInfo.Brand != "NORAVE" || gotInfo.ContactEmail != "shop@example.com" {
		t.Errorf("asked for %q %v %+v", gotKind, gotVals, gotInfo)
	}
}

// A wording that cannot be produced never blocks the send: the short fallback goes out.
func TestMessageFallsBack(t *testing.T) {
	row := dbq.FinanceInvoice{BuyerName: "Test <Buyer>"}
	pdf := PDF{Number: "N/1", FileName: "n.pdf", Bytes: []byte("%PDF")}
	for name, s := range map[string]*Service{
		"not wired": {},
		"fails": (&Service{}).WithTemplate(func(context.Context, string, map[string]string, TemplateInfo) (string, string, string, error) {
			return "", "", "", errors.New("boom")
		}),
		"empty": (&Service{}).WithTemplate(func(context.Context, string, map[string]string, TemplateInfo) (string, string, string, error) {
			return " ", "", "", nil
		}),
	} {
		m := s.message(context.Background(), "x@example.com", "b@example.com", Seller{}, row, pdf)
		if m.Subject != "Your NORAVE invoice N/1" || !strings.Contains(m.Text, "Your invoice N/1 is attached.") || !strings.Contains(m.HTML, "Your invoice N/1 is attached.") || len(m.Attachments) != 1 {
			t.Errorf("%s: %+v", name, m)
		}
		if strings.Contains(m.Text, "—") || strings.Contains(m.HTML, "—") {
			t.Errorf("%s: no em dashes in the email", name)
		}
	}
}

func TestClosingLine(t *testing.T) {
	for _, tt := range []struct {
		footer, brand, want string
	}{
		{"", "NORAVÉ", "Thank you for choosing NORAVÉ."},
		{"  ", "NORAVÉ", "Thank you for choosing NORAVÉ."},
		{"With care, NORAVÉ", "NORAVÉ", "With care, NORAVÉ"},
		{"", "", ""}, // an old invoice with no kept brand name prints as it always did
	} {
		if got := closingLine(Seller{Footer: tt.footer, BrandName: tt.brand}); got != tt.want {
			t.Errorf("closingLine(%q, %q) = %q, want %q", tt.footer, tt.brand, got, tt.want)
		}
	}
}

// A return's credit note (5b5) takes each piece's share of its invoice line; the last pieces take what is left, so a
// line's notes add up to it to the paisa, and the tax parts always add up to the credited total.
func TestLineCredit(t *testing.T) {
	// 3 pieces at ₹999 less ₹1 off, inside the home state: total 299600, taxable 285334, CGST 7133, SGST 7133.
	home := dbq.FinanceInvoiceLine{Quantity: 3, TotalPaise: 299600, TaxablePaise: 285334, CgstPaise: 7133, SgstPaise: 7133}
	away := dbq.FinanceInvoiceLine{Quantity: 3, TotalPaise: 299600, TaxablePaise: 285334, IgstPaise: 14266}
	none := dbq.CreditedOfInvoiceLineRow{}
	cases := []struct {
		name  string
		l     dbq.FinanceInvoiceLine
		q     int32
		prior dbq.CreditedOfInvoiceLineRow
		want  lineAmounts
	}{
		{"one of three, home", home, 1, none, lineAmounts{Quantity: 1, Total: 99866, Taxable: 95111, CGST: 2377, SGST: 2378}},
		{"one of three, away", away, 1, none, lineAmounts{Quantity: 1, Total: 99866, Taxable: 95111, IGST: 4755}},
		{"all three", home, 3, none, lineAmounts{Quantity: 3, Total: 299600, Taxable: 285334, CGST: 7133, SGST: 7133}},
		{"last two after one", home, 2, dbq.CreditedOfInvoiceLineRow{Quantity: 1, TotalPaise: 99866, TaxablePaise: 95111, CgstPaise: 2377, SgstPaise: 2378},
			lineAmounts{Quantity: 2, Total: 199734, Taxable: 190223, CGST: 4756, SGST: 4755}},
	}
	for _, c := range cases {
		got := lineCredit(c.l, c.q, c.prior)
		if got != c.want {
			t.Errorf("%s: got %+v; want %+v", c.name, got, c.want)
		}
		if got.Taxable+got.CGST+got.SGST+got.IGST != got.Total {
			t.Errorf("%s: parts %+v do not add up to the total", c.name, got)
		}
	}
}

package invoicepdf

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/font/sfnt"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

func signaturePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 300, 100))
	for x := 20; x < 280; x++ {
		img.Set(x, 50+(x%20)-10, color.NRGBA{A: 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func sample(t *testing.T) Doc {
	t.Helper()
	return Doc{
		Number:   "NRV/26-27/00001",
		Date:     "2026-11-13",
		IssuedAt: time.Date(2026, 11, 13, 10, 30, 0, 0, time.UTC),
		Seller: Seller{
			TradeName: "NORAVE", BrandName: "NORAVÉ", LegalName: "Test Seller Legal", Address: []string{"12 Market Road", "", "Sometown 100001"},
			GSTIN: "27AAPFU0939F1ZV", StateCode: "27", StateName: "Maharashtra", Email: "test@example.com",
			SignatoryName: "Test Signer", SignatoryTitle: "Authorised signatory",
			Terms: "Goods once sold are exchanged within 7 days.", Footer: "Thank you for choosing NORAVÉ.",
			Signature: signaturePNG(t),
		},
		BillTo:     Party{Name: "Test Buyer", Address: []string{"1 Road", "City 110001"}, Phone: "+91 98765 43210"},
		PlaceCode:  "07",
		PlaceName:  "Delhi",
		Interstate: true,
		Lines: []Line{{
			Description: "Classic Leather Belt, 34", SKU: "CLB-34", HSN: "42033000", Quantity: 2, Unit: "NOS",
			PricePaise: 149900, DiscountPaise: 10000, RateBP: 1200, TaxablePaise: 258750, IGSTPaise: 31050, TotalPaise: 289800,
		}},
		Totals: gst.Totals{TaxablePaise: 258750, IGSTPaise: 31050, TotalPaise: 289800},
		Words:  "Rupees Two Thousand Eight Hundred Ninety Eight Only",
		HSN:    []gst.HSNRow{{HSN: "42033000", RateBP: 1200, TaxablePaise: 258750, IGSTPaise: 31050}},
		Notes:  "Thank you.",
	}
}

func render(t *testing.T, d Doc) []byte {
	t.Helper()
	b, err := Render(d)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatalf("not a PDF: %q", b[:min(len(b), 8)])
	}
	return b
}

var pageRe = regexp.MustCompile(`/Type /Page[^s]`)

func pages(b []byte) int { return len(pageRe.FindAll(b, -1)) }

func TestRenderIsTheSameEveryTime(t *testing.T) {
	d := sample(t)
	want := sha256.Sum256(render(t, d))
	for i := range 20 {
		if got := sha256.Sum256(render(t, d)); got != want {
			t.Fatalf("render %d gave other bytes", i)
		}
	}
	// The server's time zone does not matter: the same moment written in another zone prints the same.
	d.IssuedAt = d.IssuedAt.In(time.FixedZone("X", -7*3600))
	if got := sha256.Sum256(render(t, d)); got != want {
		t.Fatal("the issue time's zone changed the bytes")
	}
}

func TestRenderDiffersWhenTheInvoiceDoes(t *testing.T) {
	a := render(t, sample(t))
	d := sample(t)
	d.Number = "NRV/26-27/00002"
	if bytes.Equal(a, render(t, d)) {
		t.Fatal("another number printed the same bytes")
	}
	if !bytes.Contains(a, []byte("/CreationDate(D:20261113160000")) {
		t.Fatal("the creation date is not the issue time in IST")
	}
}

func TestRenderCGSTAndSGSTInsideTheState(t *testing.T) {
	d := sample(t)
	d.Interstate, d.PlaceCode, d.PlaceName = false, "27", "Maharashtra"
	d.Lines[0].IGSTPaise, d.Lines[0].CGSTPaise, d.Lines[0].SGSTPaise = 0, 15525, 15525
	d.Totals = gst.Totals{TaxablePaise: 258750, CGSTPaise: 15525, SGSTPaise: 15525, TotalPaise: 289800}
	d.HSN = []gst.HSNRow{{HSN: "42033000", RateBP: 1200, TaxablePaise: 258750, CGSTPaise: 15525, SGSTPaise: 15525}}
	d.ShipTo = &Party{Name: "Gift Receiver", Address: []string{"9 Other Road", "Town 400001"}}
	if n := pages(render(t, d)); n != 1 {
		t.Fatalf("pages = %d, want 1", n)
	}
}

func TestRenderRunsOntoMorePages(t *testing.T) {
	d := sample(t)
	line := d.Lines[0]
	line.Description = "A rather long description of a hand stitched leather belt that wraps onto a second line, size 34"
	d.Lines = nil
	for range 100 {
		d.Lines = append(d.Lines, line)
	}
	if n := pages(render(t, d)); n < 3 {
		t.Fatalf("100 lines gave %d pages", n)
	}
}

func TestRenderKeepsTheSignatureSeeThrough(t *testing.T) {
	if !bytes.Contains(render(t, sample(t)), []byte("/SMask")) {
		t.Fatal("the signature lost its see-through background")
	}
	d := sample(t)
	d.Seller.Signature = nil
	render(t, d) // no signature leaves the space to sign by hand
	d.Seller.Signature = []byte("not a picture")
	if _, err := Render(d); err == nil {
		t.Fatal("a broken signature printed")
	}
}

func TestRenderRefusesAnIncompleteInvoice(t *testing.T) {
	for name, edit := range map[string]func(*Doc){
		"no number": func(d *Doc) { d.Number = "" },
		"no date":   func(d *Doc) { d.Date = "" },
		"no lines":  func(d *Doc) { d.Lines = nil },
	} {
		d := sample(t)
		edit(&d)
		if _, err := Render(d); !errors.Is(err, ErrNotPrintable) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestFontsCarryWhatTheyPrint(t *testing.T) {
	var buf sfnt.Buffer
	for fam, path := range fontsByFamily {
		data, err := fontFiles.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		f, err := sfnt.Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", fam, err)
		}
		// The headline face prints only the wordmark and a paper's title, never an amount: it must carry those.
		need := "₹0123456789,.·É" // É: the brand is NORAVÉ
		if fam == display {
			need = "ABCDEFGHIJKLMNOPQRSTUVWXYZÉ" + titleOf(Doc{Specimen: true}) + subjectOf(Doc{}) + subjectOf(Doc{Credit: &Credit{}})
		}
		for _, r := range need {
			if g, err := f.GlyphIndex(&buf, r); err != nil || g == 0 {
				t.Errorf("%s has no %q", fam, r)
			}
		}
	}
}

// A brand name with a letter the headline face lacks falls back to the serif instead of printing with a gap.
func TestWordmarkFallsBackWhenALetterIsMissing(t *testing.T) {
	if got := wordmarkFace("NORAVÉ"); got != display {
		t.Errorf("NORAVÉ prints in %s, want the headline face", got)
	}
	if got := wordmarkFace("NŌRAVE"); got != serif {
		t.Errorf("a missing letter prints in %s, want the serif", got)
	}
}

func TestSpecimenIsMarkedAsATest(t *testing.T) {
	d := sample(t)
	if got := titleOf(d); got != "Tax invoice NRV/26-27/00001" {
		t.Errorf("title = %q", got)
	}
	d.Specimen = true
	if got := titleOf(d); got != "Test, not a tax invoice" {
		t.Errorf("specimen title = %q", got)
	}
	if p := (&page{d: d}); p.title() != "Test, not a tax invoice" {
		t.Errorf("specimen heading = %q", p.title())
	}
}

// The lockup is the brand as the store shows it (NORAVÉ), never the GST trade name, which cannot carry the accent.
func TestWordmarkIsTheBrandNotTheTradeName(t *testing.T) {
	d := sample(t)
	d.Seller.TradeName, d.Seller.BrandName = "NORAVE", "NORAVÉ"
	if got := (&page{d: d}).wordmark(); got != "NORAVÉ" {
		t.Errorf("wordmark = %q, want NORAVÉ", got)
	}
	d.Seller.BrandName = "" // an invoice issued before the brand name was kept prints as it always did
	if got := (&page{d: d}).wordmark(); got != "NORAVE" {
		t.Errorf("old invoice wordmark = %q", got)
	}
	d.Seller.BrandName = "NORAVÉ"
	if _, err := Render(d); err != nil {
		t.Fatal(err)
	}
}

func TestItemParts(t *testing.T) {
	for _, tt := range []struct{ in, name, rest string }{
		{"Ranch Hat, M, Black, No. 07 of Batch 01", "Ranch Hat", "M, Black, No. 07 of Batch 01"},
		{"Gift wrap", "Gift wrap", ""},
		{"", "Item", ""},
	} {
		if n, r := itemParts(tt.in); n != tt.name || r != tt.rest {
			t.Errorf("itemParts(%q) = %q, %q", tt.in, n, r)
		}
	}
}

func TestHelpers(t *testing.T) {
	if got := percent(1200); got != "12%" {
		t.Errorf("percent 1200 = %q", got)
	}
	if got := percent(250); got != "2.5%" {
		t.Errorf("percent 250 = %q", got)
	}
	if got := day("2026-04-01"); got != "1 Apr 2026" {
		t.Errorf("day = %q", got)
	}
	if got := unitName("PRS"); got != "Pairs" {
		t.Errorf("unit = %q", got)
	}
}

// TestWriteSample writes a sample to look at by eye: INVOICE_PDF_SAMPLE=/path/to/dir go test -run TestWriteSample
func TestWriteSample(t *testing.T) {
	dir := os.Getenv("INVOICE_PDF_SAMPLE")
	if dir == "" {
		t.Skip("set INVOICE_PDF_SAMPLE to a folder to write sample PDFs")
	}
	d := sample(t)
	if err := os.WriteFile(filepath.Join(dir, "invoice-one.pdf"), render(t, d), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 30 {
		d.Lines = append(d.Lines, d.Lines[0])
	}
	d.ShipTo = &Party{Name: "Gift Receiver", Address: []string{"9 Other Road", "Town 400001"}}
	if err := os.WriteFile(filepath.Join(dir, "invoice-long.pdf"), render(t, d), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSignatureShrinksToFitButNeverGrows(t *testing.T) {
	cases := []struct {
		pw, ph int
		w, h   float64
	}{
		{56, 18, 56, 18},     // small: kept at its own size
		{600, 200, 156, 52},  // large: shrunk to the box height
		{1200, 100, 180, 15}, // wide: shrunk to the box width
	}
	for _, c := range cases {
		if w, h := fit(c.pw, c.ph, 180, 52); w != c.w || h != c.h {
			t.Errorf("fit(%d, %d) = %v x %v, want %v x %v", c.pw, c.ph, w, h, c.w, c.h)
		}
	}
}

// A credit note (13b-3d) prints from its invoice: it is its own document, titled and dated as a credit note, and the
// same credit note always gives the same bytes.
func TestRenderCreditNote(t *testing.T) {
	d := sample(t)
	invoiceBytes := render(t, d)
	d.Credit = &Credit{Number: "CN/26-27/00001", Date: "2026-12-03", Reason: "Came back to us: refused by the shopper", IssuedAt: d.IssuedAt.Add(48 * time.Hour)}
	credit := render(t, d)
	if bytes.Equal(credit, invoiceBytes) {
		t.Fatal("the credit note printed the same as its invoice")
	}
	if titleOf(d) != "Credit note CN/26-27/00001" || subjectOf(d) != "Credit note" || totalLabel(d) != "Total credited" {
		t.Errorf("credit note words: %q %q %q", titleOf(d), subjectOf(d), totalLabel(d))
	}
	if !bytes.Equal(render(t, d), credit) {
		t.Error("the same credit note printed other bytes")
	}
}

// Batch day (13b-4): stored invoices joined in one file keep every page of each, in order; a damaged file or none is
// refused, never a crash.
func TestJoinKeepsEachInvoiceWhole(t *testing.T) {
	short, long := sample(t), sample(t)
	line := long.Lines[0]
	long.Lines = nil
	for range 100 {
		long.Lines = append(long.Lines, line)
	}
	long.Number = "NRV/26-27/00002"
	s, l := render(t, short), render(t, long)
	at := time.Date(2026, 12, 3, 11, 0, 0, 0, ist)
	b, err := Join([][]byte{s, l, s}, at)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pages(b), pages(s)*2+pages(l); got != want {
		t.Fatalf("three invoices together gave %d pages, want %d", got, want)
	}
	if _, err := Join([][]byte{s, []byte("not a pdf")}, at); err == nil {
		t.Fatal("a damaged file was joined")
	}
	if _, err := Join(nil, at); !errors.Is(err, ErrNotPrintable) {
		t.Fatalf("no invoices: %v", err)
	}
}

// Batch day (13b-4d): the handover list takes one page per 20 parcels and refuses an empty list.
func TestRenderHandover(t *testing.T) {
	rows := make([]HandoverRow, 21)
	for i := range rows {
		rows[i] = HandoverRow{Number: "NRV-1001", Name: "Asha", City: "Thiruvananthapuram Municipal Corporation Area", Pincode: "201301", Tracking: "SR1234567890", WeightG: 450 * (i % 2)}
	}
	b, err := RenderHandover(Handover{Brand: "NORAVÉ", Courier: "Shiprocket", Day: time.Date(2026, 12, 3, 10, 0, 0, 0, ist), Rows: rows})
	if err != nil {
		t.Fatal(err)
	}
	if n := pages(b); n != 2 {
		t.Fatalf("21 parcels gave %d pages, want 2", n)
	}
	if _, err := RenderHandover(Handover{}); !errors.Is(err, ErrNoParcels) {
		t.Fatalf("an empty list: %v", err)
	}
}

// Every list downloads three ways (owner, 6 Dec 2026): the table prints across pages with its heading each time, and as
// Markdown a cell with a pipe or a line break stays in its cell; an empty list says so.
func TestTableReport(t *testing.T) {
	if f, ok := Format(""); f != "csv" || !ok {
		t.Error("no format is the spreadsheet")
	}
	if _, ok := Format("xls"); ok {
		t.Error("a format nobody offers is refused")
	}
	tb := Table{Brand: "NORAVÉ", Kicker: "Leads", Title: "Every lead", MadeAt: time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC), MadeBy: "QA Owner",
		Cols: []TableCol{{Head: "Name", Share: 2}, {Head: "Rating", Share: 1, Right: true}}, Empty: "No lead yet."}
	for range 120 {
		tb.Rows = append(tb.Rows, []string{"Agra | Tannery\nrow two", "4.5"})
	}
	md := string(TableMarkdown(tb))
	if !strings.Contains(md, "# NORAVÉ leads, Every lead") || !strings.Contains(md, "| Agra \\| Tannery row two | 4.5 |") || !strings.Contains(md, "|---|---:|") {
		t.Errorf("markdown: %.400s", md)
	}
	pdf, err := RenderTable(tb)
	if err != nil || !strings.HasPrefix(string(pdf), "%PDF") {
		t.Fatalf("pdf: %v", err)
	}
	tb.Rows = nil
	if md := string(TableMarkdown(tb)); !strings.Contains(md, "No lead yet.") {
		t.Errorf("an empty list says so: %s", md)
	}
	if _, err := RenderTable(tb); err != nil {
		t.Errorf("an empty list prints: %v", err)
	}
}

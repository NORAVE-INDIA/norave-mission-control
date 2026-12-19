package invoicepdf

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/signintech/gopdf"
)

func sampleLabel() PieceLabel {
	return PieceLabel{
		Product: "Chelsea Boot", Size: "UK 8", Colour: "Black", Piece: "No. 07 of Batch 01", SKU: "NRV-CB-42-BLK",
		MRPPaise: 1_299_900, Net: "1 pair", MadeKind: "Manufactured", Made: "Nov 2026", Country: "India",
		Maker: "NORAVE", MakerAddress: "Workshop, Street 1, City 100001", CareName: "NORAVÉ care",
		CarePhone: "+91 90000 00000", CareEmail: "care@norave.in", Order: "NRV-1042", PieceNo: 1, Pieces: 2,
	}
}

// Six labels fill an A4 sheet and the seventh starts another; a 4 by 6 label holds two.
func TestRenderLabelsSheets(t *testing.T) {
	seven := make([]PieceLabel, 7)
	for i := range seven {
		seven[i] = sampleLabel()
	}
	for _, tt := range []struct {
		sheet string
		pages int
	}{{SheetA4, 2}, {SheetLabel, 7}} {
		out, err := RenderLabels(seven, tt.sheet, "NORAVÉ", false)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(pageRe.FindAll(out, -1)); got != tt.pages {
			t.Errorf("%s: %d pages, want %d", tt.sheet, got, tt.pages)
		}
	}
	if _, err := RenderLabels(nil, SheetA4, "NORAVÉ", false); !errors.Is(err, ErrNoLabels) {
		t.Errorf("no labels: %v", err)
	}
	// A barcode no scanner reads or an address cut short is refused with the product named, never printed.
	long := sampleLabel()
	long.MakerAddress = strings.Repeat("Workshop lane and a long locality name, ", 12) + "City 100001"
	for name, l := range map[string]PieceLabel{
		"letter Code 128 cannot carry": func() PieceLabel { b := sampleLabel(); b.SKU = "NRVé"; return b }(),
		"SKU too long to scan":         func() PieceLabel { b := sampleLabel(); b.SKU = "NRV-HERITAGE-CATTLEMAN-WOOL-FELT-L-BLK"; return b }(),
		"address too long":             long,
	} {
		_, err := RenderLabels([]PieceLabel{l}, SheetA4, "NORAVÉ", false)
		var lp *LabelProblem
		if !errors.As(err, &lp) || lp.Product != "Chelsea Boot" {
			t.Errorf("%s: %v", name, err)
		}
	}
	// An order number no scanner reads is refused before its tag prints under the label.
	bad := sampleLabel()
	bad.Order = "NRV-Ä"
	var lp *LabelProblem
	if _, err := RenderLabels([]PieceLabel{bad}, SheetLabel, "NORAVÉ", false); !errors.As(err, &lp) || !strings.Contains(lp.What, "order number") {
		t.Errorf("order number with a letter a barcode cannot carry: %v", err)
	}
	// A longer address that still fits once its letters are a little smaller prints whole.
	fits := sampleLabel()
	fits.MakerAddress = "Plot 12, Industrial Focal Point, Phase 5, Near Old Bus Stand, Some Long Locality Name, City 100001"
	if _, err := RenderLabels([]PieceLabel{fits}, SheetLabel, "NORAVÉ", false); err != nil {
		t.Errorf("an address of four or five lines: %v", err)
	}
}

// INVOICE_PDF_SAMPLE=/some/dir writes sample label sheets to look at.
func TestRenderLabelsSample(t *testing.T) {
	dir := os.Getenv("INVOICE_PDF_SAMPLE")
	if dir == "" {
		t.Skip("set INVOICE_PDF_SAMPLE to write sample label sheets")
	}
	long := sampleLabel()
	long.Product = "Heritage Cattleman Hat in Fine Wool Felt with a Hand Stitched Band"
	labels := []PieceLabel{sampleLabel(), long, sampleLabel()}
	for name, sheet := range map[string]string{"labels-a4.pdf": SheetA4, "labels-4x6.pdf": SheetLabel} {
		out, err := RenderLabels(labels, sheet, "NORAVÉ", name == "labels-4x6.pdf")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), out, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// A size with a barcode gets it on its box label (S17c), the one Mission Control's scanner reads, even when its SKU
// would be too long for a Code 128 that scans; a wrong last digit is refused with the product named.
func TestBoxLabelCarriesTheSizeBarcode(t *testing.T) {
	l := sampleLabel()
	l.SKU = strings.Repeat("NRV-LONG-SKU-", 6)
	l.Barcode = validEAN("200958425483")
	if _, err := RenderLabels([]PieceLabel{l}, SheetA4, "NORAVÉ", false); err != nil {
		t.Fatalf("a long SKU prints when the size has a barcode: %v", err)
	}
	l.Barcode = "2009584254839"
	var lp *LabelProblem
	if _, err := RenderLabels([]PieceLabel{l}, SheetA4, "NORAVÉ", false); !errors.As(err, &lp) || lp.Product != "Chelsea Boot" {
		t.Fatalf("a wrong barcode is refused naming the product, got %v", err)
	}
	// The bars sit inside the box label's barcode area with their quiet zones, wide enough for a shop scanner.
	start, m := eanLayout(0, barW)
	if m < eanMinModule || start < eanQuietL*m {
		t.Fatalf("box label bars %.3f mm, start %.1f pt", m/mm, start)
	}
}

// The gift card is one page; the longest note the store takes wraps inside the card, and a word wider than the card
// is broken rather than run off its edge.
func TestRenderGiftCard(t *testing.T) {
	long := strings.Repeat("A note that runs on ", 9) + "and on."
	for _, note := range []string{"Happy birthday.\nWith love, A.", long, strings.Repeat("x", 200)} {
		out, err := RenderGiftCard(GiftCard{Brand: "NORAVÉ", Note: note})
		if err != nil {
			t.Fatal(err)
		}
		if got := len(pageRe.FindAll(out, -1)); got != 1 {
			t.Errorf("%d pages, want 1", got)
		}
	}
	pdf, err := startPDF(gopdf.Rect{W: cardW, H: cardH}, "test")
	if err != nil {
		t.Fatal(err)
	}
	p := &pdfPen{pdf: pdf}
	f := cardFont{serif, 7, 0, false}
	w := cardW - 2*cardMargin
	lines := wrapNote(p, strings.Repeat("x", 200)+"\nend", f, w)
	if len(lines) < 3 || lines[len(lines)-1] != "end" {
		t.Fatalf("lines: %q", lines)
	}
	for _, l := range lines {
		if p.width(l, f) > w {
			t.Errorf("%q runs off the card", l)
		}
	}
	if got := wrapNote(p, "One\nTwo", f, w); len(got) != 2 {
		t.Errorf("the shopper's own line break was lost: %q", got)
	}
}

package invoicepdf

import (
	"errors"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/oned"
	"github.com/signintech/gopdf"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// validEAN makes a 13 digit code with the right last digit from 12 digits.
func validEAN(body string) string {
	sum := 0
	for i, d := range body {
		n := int(d - '0')
		if i%2 == 1 {
			n *= 3
		}
		sum += n
	}
	return body + strconv.Itoa((10-sum%10)%10)
}

// printed rasterises bars the way a printer at dpi would put them on a sticker w points wide, blurring by blur
// pixels for a cheap printer's ink spread.
func printed(bars []bar, w float64, dpi float64, blur int) *image.Gray {
	scale := dpi / 72
	img := image.NewGray(image.Rect(0, 0, int(math.Ceil(w*scale)), 60))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	for _, b := range bars {
		for x := int(math.Round(b.x * scale)); x < int(math.Round((b.x+b.w)*scale)); x++ {
			for y := 0; y < 60; y++ {
				img.SetGray(x, y, color.Gray{})
			}
		}
	}
	if blur == 0 {
		return img
	}
	out := image.NewGray(img.Rect)
	for y := 0; y < 60; y++ {
		for x := 0; x < img.Rect.Dx(); x++ {
			sum, n := 0, 0
			for dx := -blur; dx <= blur; dx++ {
				if xx := x + dx; xx >= 0 && xx < img.Rect.Dx() {
					sum += int(img.GrayAt(xx, y).Y)
					n++
				}
			}
			out.SetGray(x, y, color.Gray{Y: uint8(sum / n)})
		}
	}
	return out
}

func scan(t *testing.T, img image.Image) string {
	t.Helper()
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	r, err := oned.NewEAN13Reader().Decode(bmp, nil)
	if err != nil {
		return ""
	}
	return r.GetText()
}

// Print then scan (S17c): the bars the PDF draws on each sticker size, printed at a label printer's 203 dpi and an
// office printer's 300 dpi, and again blurred like a cheap printer, read back as the same code, for 1,000 codes.
func TestStickersScanBackAsTheirCode(t *testing.T) {
	r := rand.New(rand.NewPCG(17, 3))
	sheets := map[string]float64{"a4": a4Stickers.w, "roll": roll.w}
	for sheet, w := range sheets {
		pad := stickerPad(map[string]float64{"a4": a4Stickers.h, "roll": roll.h}[sheet])
		start, m := eanLayout(pad, w-2*pad)
		if m < eanMinModule {
			t.Fatalf("%s: bars %.3f mm wide, under the 0.264 mm a shop scanner reads", sheet, m/mm)
		}
		if start-eanQuietL*m < 0 || start+(eanModules+eanQuietR)*m > w {
			t.Fatalf("%s: the quiet zones do not fit on the sticker", sheet)
		}
		for i := range 1000 {
			body := "2"
			for range 11 {
				body += strconv.Itoa(r.IntN(10))
			}
			code := validEAN(body)
			bc, err := eanBars(code)
			if err != nil {
				t.Fatal(err)
			}
			bars := barsOf(bc, start, m)
			for _, c := range []struct {
				dpi  float64
				blur int
			}{{203, 0}, {300, 0}, {300, 1}} {
				if got := scan(t, printed(bars, w, c.dpi, c.blur)); got != code {
					t.Fatalf("%s sticker %d at %v dpi, blur %d: read %q, want %q", sheet, i, c.dpi, c.blur, got, code)
				}
			}
		}
	}
}

func TestStickerSheetsAndBlanks(t *testing.T) {
	label := catalog.SizeLabel{Product: "Ranch Felt Cowboy Hat", Size: "M", Colour: "Tan", SKU: "NRV-HAT-RANCH-M-TAN", Barcode: validEAN("200958425483"), MRPPaise: 149900}
	many := func(n int) []catalog.SizeLabel {
		out := make([]catalog.SizeLabel, n)
		for i := range out {
			out[i] = label
		}
		return out
	}
	for _, c := range []struct {
		name        string
		labels      []catalog.SizeLabel
		sheet       string
		skip, pages int
	}{
		{"one A4 sheet holds 65", many(65), "a4", 0, 1},
		{"the 66th starts a second sheet", many(66), "a4", 0, 2},
		{"a used sheet: 10 after 60 blanks spill onto a new one", many(10), "a4", 60, 2},
		{"a skip past the sheet is ignored", many(3), "a4", 99, 1},
		{"the label printer prints one a page", many(3), "roll", 5, 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := RenderSizeLabels(c.labels, catalog.LabelLayout{Sheet: c.sheet, Show: "full", Skip: c.skip}, "NORAVÉ")
			if err != nil {
				t.Fatal(err)
			}
			if got := pages(out); got != c.pages {
				t.Fatalf("pages = %d, want %d", got, c.pages)
			}
		})
	}
	bad := label
	bad.Barcode = "2009584254839"
	var lp *LabelProblem
	if _, err := RenderSizeLabels([]catalog.SizeLabel{bad}, catalog.LabelLayout{Sheet: "a4"}, "NORAVÉ"); !errors.As(err, &lp) {
		t.Fatalf("a wrong last digit is refused with the product named, got %v", err)
	}
	if _, err := RenderSizeLabels(nil, catalog.LabelLayout{Sheet: "a4"}, "NORAVÉ"); !errors.Is(err, ErrNoSizeLabels) {
		t.Fatalf("nothing to print is refused, got %v", err)
	}
}

// A long name or SKU gets smaller before it is ever cut, and is cut with an ellipsis only when even the smallest size
// is too wide, never running past the sticker.
func TestLongTextShrinksBeforeItIsCut(t *testing.T) {
	pdf, err := startPDF(*gopdf.PageSizeA4, "test")
	if err != nil {
		t.Fatal(err)
	}
	pdf.AddPage()
	p := &page{pdf: pdf}
	steps := []fitStep{{4.8, 0}, {4.3, 0}, {3.8, 0}}
	const w = 70.0
	width := func(s string) float64 {
		tw, err := pdf.MeasureTextWidth(s)
		if err != nil {
			t.Fatal(err)
		}
		return tw
	}
	if got, _ := p.fitText(sans, ink, "Ranch Hat", w, steps); got != "Ranch Hat" || p.size != 4.8 {
		t.Fatalf("a short name keeps the first size: %q at %v", got, p.size)
	}
	mid := "Ranch Felt Cowboy Hat Classic"
	if got, _ := p.fitText(sans, ink, mid, w, steps); got != mid || p.size == 4.8 || width(got) > w {
		t.Fatalf("a longer name shrinks and stays whole: %q at %v", got, p.size)
	}
	long := "Ranch Felt Cowboy Hat Classic Western Edition With A Very Long Name"
	got, _ := p.fitText(sans, ink, long, w, steps)
	if got == long || !strings.HasSuffix(got, "…") || p.size != 3.8 || width(got) > w {
		t.Fatalf("a name too long even at the smallest size is cut to fit: %q at %v, %.1f wide", got, p.size, width(got))
	}
}

// Every layout draws, on both sheets, with long text and without an MRP where none is shown.
func TestEveryLayoutDraws(t *testing.T) {
	long := catalog.SizeLabel{Product: strings.Repeat("Ranch Felt Cowboy Hat ", 5), Size: "Extra Extra Large", Colour: "Desert Sand Tan",
		SKU: strings.Repeat("NRV-HAT-RANCH-", 4), Barcode: validEAN("200958425483"), MRPPaise: 12_99_999}
	for _, show := range []string{"full", "code", "bars"} {
		for _, sheet := range []string{"a4", "roll"} {
			if _, err := RenderSizeLabels([]catalog.SizeLabel{long, long}, catalog.LabelLayout{Sheet: sheet, Show: show}, "NORAVÉ"); err != nil {
				t.Errorf("%s on %s: %v", show, sheet, err)
			}
		}
	}
}

package seller

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/aiwrite"
)

func goodInput() Input {
	sig := "0193b3a0-0000-7000-8000-000000000001"
	return Input{
		LegalName: " Test  Legal Name ", TradeName: "NORAVE", GSTIN: "27aapfu0939f1zv", AddressLine1: "12 Market Road",
		City: "Sometown", Pincode: "100001", Email: " Accounts@Example.com ", Phone: "+91 98765 43210",
		SignatureID: &sig, SignatoryName: "Test Signer", SeriesPrefix: "nrv", Terms: "Goods once sold\r\nare exchanged within 7 days.",
	}
}

func TestCleanAcceptsAndTidies(t *testing.T) {
	out, g, bad := goodInput().Clean()
	if len(bad) > 0 {
		t.Fatalf("refused: %v", bad)
	}
	if out.LegalName != "Test Legal Name" || out.GSTIN != "27AAPFU0939F1ZV" || g.StateCode != "27" || out.Email != "accounts@example.com" ||
		out.Phone != "9876543210" || out.SeriesPrefix != "NRV" || out.SignatoryTitle != "Authorised signatory" || out.Terms != "Goods once sold\nare exchanged within 7 days." {
		t.Fatalf("cleaned: %+v", out)
	}
}

func TestCleanRefusesWithPlainMessages(t *testing.T) {
	for field, change := range map[string]func(*Input){
		"gstin":          func(in *Input) { in.GSTIN = "27AAPFU0939F1ZX" },
		"pincode":        func(in *Input) { in.Pincode = "012345" },
		"email":          func(in *Input) { in.Email = "not an email" },
		"phone":          func(in *Input) { in.Phone = "12345" },
		"series_prefix":  func(in *Input) { in.SeriesPrefix = "NORAV" },
		"legal_name":     func(in *Input) { in.LegalName = "  " },
		"signatory_name": func(in *Input) { in.SignatoryName = "" },
		"footer":         func(in *Input) { in.Footer = "two\nlines" },
	} {
		in := goodInput()
		change(&in)
		_, _, bad := in.Clean()
		if bad[field] == "" {
			t.Errorf("%s: want a message, got %v", field, bad)
		}
	}
}

// CN is kept for credit notes (13b-3d): refused as the invoice series with the reason, in plain words.
func TestCleanKeepsCNForCreditNotes(t *testing.T) {
	in := goodInput()
	in.SeriesPrefix = "cn"
	if _, _, bad := in.Clean(); bad["series_prefix"] != "CN is kept for credit notes. Use other letters, for example NRV." {
		t.Errorf("series_prefix: %q", bad["series_prefix"])
	}
}

// signature draws a dark stroke on a see-through canvas with a wide empty margin.
func signature(t *testing.T, w, h int, opaque bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if opaque {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				img.Set(x, y, color.White)
			}
		}
	}
	for x := w / 4; x < w*3/4; x++ {
		for y := h/2 - 3; y < h/2+3; y++ {
			img.Set(x, y, color.NRGBA{A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCleanSignatureTrimsToTheInk(t *testing.T) {
	out, w, h, sum, err := CleanSignature(signature(t, 1000, 400, false))
	if err != nil {
		t.Fatal(err)
	}
	// The stroke is 500 by 6, plus an 8 pixel margin on every side.
	if w != 500+2*signaturePad || h != 6+2*signaturePad || len(sum) != 64 {
		t.Fatalf("size %dx%d sum %q", w, h, sum)
	}
	if _, err := png.Decode(bytes.NewReader(out)); err != nil {
		t.Fatalf("not a PNG: %v", err)
	}
}

func TestCleanSignatureShrinksLargeOnes(t *testing.T) {
	_, w, h, _, err := CleanSignature(signature(t, 3200, 900, false))
	if err != nil {
		t.Fatal(err)
	}
	if w > maxSignatureW || h > maxSignatureH {
		t.Fatalf("not shrunk: %dx%d", w, h)
	}
}

func TestCleanSignatureRefusals(t *testing.T) {
	var jpg bytes.Buffer
	_ = jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 10, 10)), nil)
	empty := image.NewNRGBA(image.Rect(0, 0, 50, 50))
	var blank bytes.Buffer
	_ = png.Encode(&blank, empty)
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"jpeg":         {jpg.Bytes(), ErrNotPNG},
		"solid":        {signature(t, 300, 100, true), ErrNotSeeThrough},
		"blank":        {blank.Bytes(), ErrNoInk},
		"nothing":      {nil, ErrTooLarge},
		"not an image": {[]byte("hello"), ErrNotPNG},
	} {
		if _, _, _, _, err := CleanSignature(c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
}

// FuzzCleanSignature: any bytes either are refused with one of the known reasons or come out as a PNG within the
// limits. Never a panic.
func FuzzCleanSignature(f *testing.F) {
	img := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	img.Set(10, 10, color.NRGBA{A: 255})
	var seed bytes.Buffer
	_ = png.Encode(&seed, img)
	f.Add(seed.Bytes())
	f.Add([]byte("\x89PNG\r\n\x1a\n"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		out, w, h, sum, err := CleanSignature(data)
		if err != nil {
			if !errors.Is(err, ErrNotPNG) && !errors.Is(err, ErrNotSeeThrough) && !errors.Is(err, ErrNoInk) && !errors.Is(err, ErrTooLarge) {
				t.Fatalf("unknown refusal: %v", err)
			}
			return
		}
		if w < 1 || h < 1 || w > maxSignatureW || h > maxSignatureH || len(sum) != 64 || len(out) == 0 {
			t.Fatalf("bad result %dx%d", w, h)
		}
	})
}

// TestDefaultWordsPass: every default the form offers to put back passes the seller's own checks and the house rules
// (Phase D, Db), so restoring one can never be refused on Save.
func TestDefaultWordsPass(t *testing.T) {
	in := goodInput()
	in.Terms, in.Footer, in.SignatoryTitle = Defaults.Terms, Defaults.Footer, Defaults.SignatoryTitle
	out, _, bad := in.Clean()
	for _, f := range []string{"terms", "footer", "signatory_title"} {
		if bad[f] != "" {
			t.Errorf("the default %s is refused: %s", f, bad[f])
		}
	}
	if out.Terms != Defaults.Terms || out.Footer != Defaults.Footer || out.SignatoryTitle != Defaults.SignatoryTitle {
		t.Errorf("the defaults change on save: %+v", out)
	}
	for _, w := range []string{Defaults.Terms, Defaults.Footer, Defaults.SignatoryTitle} {
		if p := aiwrite.CheckWords(w); len(p) > 0 {
			t.Errorf("%q breaks a house rule: %v", w, p)
		}
		if strings.Contains(strings.ToUpper(strings.ReplaceAll(w, "norave.in", "")), "NORAV") {
			t.Errorf("%q names the brand: papers take it from Brand and site", w)
		}
	}
}

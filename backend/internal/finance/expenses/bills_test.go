package expenses

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 90, A: 255}) //nolint:gosec // a test pattern
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func codeOf(err error) string {
	var p *httpapi.Problem
	if errors.As(err, &p) {
		return p.Code + ":" + p.Message
	}
	return ""
}

// Phase 9c: a bill is a photo or a PDF; an iPhone HEIC photo is refused in words; anything else is refused.
func TestDeclaredKind(t *testing.T) {
	for ct, want := range map[string]string{"application/pdf": "application/pdf", "image/jpeg": "image/jpeg", "IMAGE/PNG; x=1": "image/png", "image/webp": "image/webp"} {
		if got, err := declaredKind(ct); err != nil || got != want {
			t.Errorf("%s: %q %v", ct, got, err)
		}
	}
	if _, err := declaredKind("image/heic"); !errors.Is(err, errBillHEIC) {
		t.Errorf("HEIC: %v", err)
	}
	for _, ct := range []string{"text/html", "image/svg+xml", "application/zip", ""} {
		if _, err := declaredKind(ct); !errors.Is(err, errBillType) {
			t.Errorf("%q accepted: %v", ct, err)
		}
	}
}

func TestCleanFileName(t *testing.T) {
	for in, want := range map[string]string{
		"AWS invoice.pdf":                      "AWS invoice.pdf",
		`C:\Users\me\bill.jpg`:                 "bill.jpg",
		"../../etc/passwd":                     "passwd",
		"  \x00bill\x1b.pdf ":                  "bill.pdf",
		"":                                     "Bill",
		"/":                                    "Bill",
		string(bytes.Repeat([]byte("a"), 200)): string(bytes.Repeat([]byte("a"), 120)),
	} {
		if got := cleanFileName(in); got != want {
			t.Errorf("cleanFileName(%q) = %q, want %q", in, got, want)
		}
	}
}

// What is stored: a PDF as sent; a photo re-encoded as JPEG (nothing but the picture survives) and shrunk to the
// longest side kept; HEIC and other files refused, whatever they were called.
func TestReadyBill(t *testing.T) {
	pdf := []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n")
	out, ct, err := readyBill(pdf)
	if err != nil || ct != pdfType || !bytes.Equal(out, pdf) {
		t.Errorf("a PDF: %s %v", ct, err)
	}

	out, ct, err = readyBill(pngOf(t, 40, 30))
	if err != nil || ct != jpegType {
		t.Fatalf("a PNG photo: %s %v", ct, err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(out))
	if err != nil || cfg.Width != 40 || cfg.Height != 30 {
		t.Errorf("re-encoded photo: %+v %v", cfg, err)
	}

	// A JPEG carrying camera data comes out without it.
	var src bytes.Buffer
	_ = jpeg.Encode(&src, image.NewGray(image.Rect(0, 0, 20, 20)), nil)
	exif := append([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x1E}, append([]byte("Exif\x00\x00SECRET-PHONE-CAMERA"), src.Bytes()[2:]...)...)
	if out, _, err = readyBill(exif); err != nil || bytes.Contains(out, []byte("SECRET-PHONE-CAMERA")) {
		t.Errorf("camera data kept or refused: %v", err)
	}

	big := pngOf(t, 3600, 1200)
	if out, _, err = readyBill(big); err != nil {
		t.Fatal(err)
	}
	if cfg, _ := jpeg.DecodeConfig(bytes.NewReader(out)); cfg.Width != billSide || cfg.Height != 1000 {
		t.Errorf("a large photo kept %dx%d", cfg.Width, cfg.Height)
	}

	heic := append([]byte{0, 0, 0, 0x18}, []byte("ftypheic\x00\x00\x00\x00mif1heic")...)
	if _, _, err := readyBill(heic); codeOf(err) != codeOf(errBillHEIC) {
		t.Errorf("HEIC: %v", err)
	}
	for name, data := range map[string][]byte{"a web page": []byte("<html><script>alert(1)</script></html>"), "nothing": {}, "a zip": []byte("PK\x03\x04rest")} {
		if _, _, err := readyBill(data); codeOf(err) != codeOf(errBillType) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCleanBillIDs(t *testing.T) {
	id := "11111111-1111-4111-8111-111111111111"
	if got, ok := cleanBillIDs([]string{id, id}); !ok || len(got) != 1 {
		t.Errorf("twice: %v %v", got, ok)
	}
	if _, ok := cleanBillIDs([]string{"bills/../x"}); ok {
		t.Error("a key was taken as a bill id")
	}
}

// A see-through PNG goes on white, never black; a photo too large to read safely is refused.
func TestReadyBillAlphaAndPixels(t *testing.T) {
	clear := image.NewNRGBA(image.Rect(0, 0, 8, 8)) // fully see-through
	var b bytes.Buffer
	if err := png.Encode(&b, clear); err != nil {
		t.Fatal(err)
	}
	out, _, err := readyBill(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if r, g, bl, _ := img.At(4, 4).RGBA(); r>>8 < 240 || g>>8 < 240 || bl>>8 < 240 {
		t.Errorf("a see-through bill came out dark: %d %d %d", r>>8, g>>8, bl>>8)
	}
	// 5,000 by 4,500 is 22.5 megapixels: over the bill limit, under the media library's.
	huge := image.NewGray(image.Rect(0, 0, 5000, 4500))
	var h bytes.Buffer
	if err := png.Encode(&h, huge); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readyBill(h.Bytes()); codeOf(err) != codeOf(errBillTooLarge) {
		t.Errorf("a 22.5 megapixel photo: %v", err)
	}
}

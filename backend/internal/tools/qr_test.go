package tools

import (
	"bytes"
	"errors"
	"image/png"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

const store = "https://norave.in"

func TestStoreAddress(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"/collections/hats", "https://norave.in/collections/hats", true},
		{"  https://norave.in/p/belt?size=34  ", "https://norave.in/p/belt?size=34", true},
		{"https://NORAVE.in/#top", "https://NORAVE.in/", true},
		{"/", "https://norave.in/", true},
		{"", "", false},
		{"https://evil.example/collections", "", false},
		{"http://norave.in/", "", false},
		{"//evil.example/x", "", false},
		{"javascript:alert(1)", "", false},
		{"https://user@norave.in/", "", false},
		{"norave.in/hats", "", false},
		{"/" + strings.Repeat("a", 600), "", false},
	}
	for _, c := range tests {
		got, err := StoreAddress(store, c.in)
		if c.ok != (err == nil) || got != c.want {
			t.Errorf("StoreAddress(%q) = %q, %v; want %q ok=%v", c.in, got, err, c.want, c.ok)
		}
		var p *httpapi.Problem
		if err != nil && (!errors.As(err, &p) || p.Fields["address"] == "") {
			t.Errorf("StoreAddress(%q): a refusal names the address field: %v", c.in, err)
		}
	}
}

func TestQRFile(t *testing.T) {
	svg, err := QRFile(store, "/collections/hats", "svg")
	if err != nil || svg.Type != "image/svg+xml" || svg.Name != "norave-qr-collections-hats.svg" || !bytes.HasPrefix(svg.Bytes, []byte("<svg")) {
		t.Fatalf("svg: %+v %v", svg.Name, err)
	}
	pngFile, err := QRFile(store, "/", "png")
	if err != nil || pngFile.Name != "norave-qr-home.png" {
		t.Fatalf("png: %v %v", pngFile.Name, err)
	}
	img, err := png.Decode(bytes.NewReader(pngFile.Bytes))
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	if b.Dx() != b.Dy() || b.Dx() < 1000 || b.Dx() > pngWidth {
		t.Errorf("png size %v", b)
	}
	// The quiet margin is white; the top left finder square starts right after it, dark.
	dark, _ := matrix("https://norave.in/")
	scale := b.Dx() / len(dark)
	if r, _, _, _ := img.At(1, 1).RGBA(); r == 0 {
		t.Error("the corner must be white")
	}
	if r, _, _, _ := img.At(quiet*scale+1, quiet*scale+1).RGBA(); r != 0 {
		t.Error("the finder square must be dark")
	}
	if _, err := QRFile(store, "/", "gif"); err == nil {
		t.Error("only png and svg")
	}
	if _, err := QRFile(store, "https://evil.example/", "png"); err == nil {
		t.Error("only the store's addresses")
	}
}

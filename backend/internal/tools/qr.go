// Package tools holds Mission Control's Tools screen (Phase 17d): small makers that store nothing. The QR code maker
// is here; the visiting card follows in 17d2.
// Plan: norave-workspace/08-strategy/tech/PHASE-17-SHARE-TOOLS-PLAN.md.
package tools

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/url"
	"strings"

	"github.com/boombuler/barcode/qr"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

const (
	quiet    = 4    // modules of white around the code, the size scanners expect
	pngWidth = 1200 // about 10 cm at 300 dpi: sharp on a print and on a screen
	maxLen   = 500  // an address longer than this makes a code too dense to scan from a print
)

// File is a made file and its name for the download.
type File struct {
	Name  string
	Type  string
	Bytes []byte
}

func refuse(msg string) error {
	return &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the address.", Fields: map[string]string{"address": msg}}
}

// StoreAddress turns what was typed (a whole store address, or a path such as /collections/hats) into the full address
// on the store. Only the store's own addresses are made into codes, so a printed code always lands on NORAVÉ.
func StoreAddress(store, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	base, err := url.Parse(store)
	if err != nil || base.Host == "" {
		return "", fmt.Errorf("tools: the store's address is not set")
	}
	if raw == "" {
		return "", refuse("Type an address on the store, like /collections/hats.")
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		raw = strings.TrimRight(store, "/") + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != base.Scheme || !strings.EqualFold(u.Host, base.Host) || u.User != nil {
		return "", refuse("Only addresses on the store make a code. Start it with " + base.Host + " or a /.")
	}
	u.Fragment = ""
	out := u.String()
	if len(out) > maxLen {
		return "", refuse("That address is too long to scan from a print. Use a shorter one.")
	}
	return out, nil
}

// matrix is the code's dark modules, quiet zone included: dark[y][x].
func matrix(addr string) ([][]bool, error) {
	code, err := qr.Encode(addr, qr.M, qr.Auto)
	if err != nil {
		return nil, fmt.Errorf("make the qr code: %w", err)
	}
	n := code.Bounds().Dx()
	side := n + 2*quiet
	dark := make([][]bool, side)
	for y := range dark {
		dark[y] = make([]bool, side)
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			r, _, _, _ := code.At(x, y).RGBA()
			dark[y+quiet][x+quiet] = r == 0
		}
	}
	return dark, nil
}

// SVG is the code as one path, black on white, sharp at any size.
func SVG(addr string) ([]byte, error) {
	dark, err := matrix(addr)
	if err != nil {
		return nil, err
	}
	side := len(dark)
	var b bytes.Buffer
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, side, side)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#ffffff"/><path fill="#000000" d="`, side, side)
	for y, row := range dark {
		for x, on := range row {
			if on {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.Bytes(), nil
}

// PNG is the code about pngWidth wide, each module a whole number of pixels so its edges stay sharp.
func PNG(addr string) ([]byte, error) {
	dark, err := matrix(addr)
	if err != nil {
		return nil, err
	}
	side := len(dark)
	scale := max(pngWidth/side, 1)
	img := image.NewGray(image.Rect(0, 0, side*scale, side*scale))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	for y, row := range dark {
		for x, on := range row {
			if !on {
				continue
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetGray(x*scale+dx, y*scale+dy, color.Gray{})
				}
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, fmt.Errorf("write the qr png: %w", err)
	}
	return b.Bytes(), nil
}

// fileName names the download after the address's path, so a folder of codes reads at a glance.
func fileName(addr, ext string) string {
	u, _ := url.Parse(addr)
	return "norave-qr-" + slug(u.Path, "home") + "." + ext
}

// slug is s in lower case letters and digits joined by dashes, at most 60; empty stands in when nothing is left.
func slug(s, empty string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	name := strings.Trim(b.String(), "-")
	if len(name) > 60 {
		name = strings.Trim(name[:60], "-")
	}
	if name == "" {
		name = empty
	}
	return name
}

// QRFile makes the code for an address on the store as an SVG or a PNG.
func QRFile(store, raw, format string) (File, error) {
	addr, err := StoreAddress(store, raw)
	if err != nil {
		return File{}, err
	}
	switch format {
	case "png":
		b, err := PNG(addr)
		return File{Name: fileName(addr, "png"), Type: "image/png", Bytes: b}, err
	case "svg", "":
		b, err := SVG(addr)
		return File{Name: fileName(addr, "svg"), Type: "image/svg+xml", Bytes: b}, err
	default:
		return File{}, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Choose PNG or SVG."}
	}
}

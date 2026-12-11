package tools

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

func good() CardInput {
	return CardInput{Name: "Simran  Dhindsa ", Title: "Founder", Subtext: "ESTD 2026", Tagline: "Western Couture", Phone: "+91 78885 97199",
		Email: "norave.india@gmail.com", Shop: "norave.in", Instagram: "@norave.india"}
}

func TestCleanCard(t *testing.T) {
	out, err := CleanCard(good())
	if err != nil || out.Name != "Simran Dhindsa" {
		t.Fatalf("a good card: %+v %v", out, err)
	}
	if _, err := CleanCard(CardInput{Name: "Akash"}); err != nil {
		t.Errorf("only the name is needed: %v", err)
	}
	tests := []struct {
		field string
		edit  func(*CardInput)
	}{
		{"name", func(c *CardInput) { c.Name = "  " }},
		{"name", func(c *CardInput) { c.Name = strings.Repeat("a", 33) }},
		{"title", func(c *CardInput) { c.Title = "Founder — CEO" }},
		{"tagline", func(c *CardInput) { c.Tagline = "Western -- Couture" }},
		{"shop", func(c *CardInput) { c.Shop = "<b>norave.in</b>" }},
		{"email", func(c *CardInput) { c.Email = "norave at gmail" }},
		{"phone", func(c *CardInput) { c.Phone = "12345" }},
		{"phone", func(c *CardInput) { c.Phone = "call me" }},
		{"instagram", func(c *CardInput) { c.Instagram = "norave.india" }},
		{"name", func(c *CardInput) { c.Name = "Simran 😀" }},
		{"tagline", func(c *CardInput) { c.Tagline = "西部" }},
	}
	for _, tt := range tests {
		in := good()
		tt.edit(&in)
		_, err := CleanCard(in)
		var p *httpapi.Problem
		if !errors.As(err, &p) || p.Fields[tt.field] == "" {
			t.Errorf("%+v: want a refusal on %s, got %v", in, tt.field, err)
		}
	}
}

func TestCardDefaults(t *testing.T) {
	fallback := CardDefaults(site.CardFacts{}, "Akash", "https://norave.in")
	if fallback.Phone != "+91 78885 97199" || fallback.Title != "Team member" || fallback.Shop != "norave.in" {
		t.Fatalf("original card defaults: %+v", fallback)
	}
	c := CardDefaults(site.CardFacts{Brand: "NORAVÉ", Email: "a@b.co", Phone: "+91 98765 43210", Instagram: "@norave.india"}, "Harman", "https://www.norave.in")
	if c.Name != "Harman" || c.Subtext != "ESTD 2026" || c.Shop != "norave.in" || c.Email != "a@b.co" || c.Instagram != "@norave.india" {
		t.Errorf("defaults: %+v", c)
	}
	if _, err := CleanCard(c); err != nil {
		t.Errorf("the defaults pass their own checks: %v", err)
	}
}

func TestCardFile(t *testing.T) {
	pdf, err := CardFile("NORAVÉ", good(), "pdf")
	if err != nil || pdf.Type != "application/pdf" || pdf.Name != "norave-visiting-card-simran-dhindsa.pdf" || !bytes.HasPrefix(pdf.Bytes, []byte("%PDF")) {
		t.Fatalf("pdf: %s %v", pdf.Name, err)
	}
	for _, side := range []string{"front", "back"} {
		f, err := CardFile("NORAVÉ", good(), side)
		if err != nil || f.Name != "norave-visiting-card-simran-dhindsa-"+side+".png" {
			t.Fatalf("%s: %s %v", side, f.Name, err)
		}
		img, err := png.Decode(bytes.NewReader(f.Bytes))
		if err != nil {
			t.Fatal(err)
		}
		// 89 by 51 mm at 600 dpi, and ink somewhere on the white.
		if b := img.Bounds(); b.Dx() != 2102 || b.Dy() != 1205 || !inked(img) {
			t.Errorf("%s: %v, inked %v", side, b, inked(img))
		}
	}
	if _, err := CardFile("NORAVÉ", CardInput{}, "pdf"); err == nil {
		t.Error("a card without a name is refused")
	}
	if _, err := CardFile("NORAVÉ", good(), "gif"); err == nil {
		t.Error("only the pdf, the front and the back")
	}
}

func inked(img image.Image) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += 3 {
		for x := b.Min.X; x < b.Max.X; x += 3 {
			if r, _, _, _ := img.At(x, y).RGBA(); r < 0x4000 {
				return true
			}
		}
	}
	return false
}

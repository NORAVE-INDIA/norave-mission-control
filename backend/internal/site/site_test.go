package site

import (
	"encoding/json"
	"strings"
	"testing"
)

const goodID = "018f0000-0000-7000-8000-0000000000aa"

func TestHeroFromAsset(t *testing.T) {
	variants := []byte(`[{"ratio":"orig","width":1920,"height":1080,"key":"m/a/1920.webp","bytes":1},{"ratio":"orig","width":640,"height":360,"key":"m/a/640.webp","bytes":1}]`)
	h, err := heroFromAsset("https://media.example/", variants, "A hat", Focus{X: 50, Y: 60})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(h)
	want := `{"image":"https://media.example/m/a/1920.webp","alt":"A hat","focus":"50% 60%"}`
	if string(raw) != want {
		t.Fatalf("hero shape\n got %s\nwant %s", raw, want)
	}
	if !strings.HasPrefix(h.Image, "https://") {
		t.Errorf("the address must be https: %s", h.Image)
	}
	if _, err := heroFromAsset("", variants, "", Focus{}); err == nil {
		t.Error("no public base must be refused")
	}
	if _, err := heroFromAsset("https://media.example", []byte(`[]`), "", Focus{}); err == nil {
		t.Error("no original picture must be refused")
	}
}

func TestValidLink(t *testing.T) {
	cases := map[string]bool{
		"/products": true, "/": true, "https://norave.in/x": true, "HTTPS://norave.in": true,
		"": false, "javascript:alert(1)": false, "//evil.com": false, "http://norave.in": false,
		"/a b": false, `/a\b`: false, "data:text/html,x": false, "https://user@host.com": false, "https://": false,
		"/\t/evil.com": false, "/\n/evil.com": false, "/a\x01b": false, "/a\x7fb": false,
	}
	for in, want := range cases {
		if got := validLink(in); got != want {
			t.Errorf("validLink(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestCheckHome(t *testing.T) {
	long := strings.Repeat("a", 121)
	cases := []struct {
		name    string
		in      HomeInput
		badKey  string
		problem string
	}{
		{"fine", HomeInput{Headline: "Hello", CTA: &CTA{Label: "Shop", Href: "/products"}, Hero: &HeroInput{AssetID: goodID, Focus: &Focus{X: 100, Y: 0}}}, "", ""},
		{"headline too long", HomeInput{Headline: long}, "home.headline", ""},
		{"half a button", HomeInput{CTA: &CTA{Label: "Shop"}}, "", "CTA_INCOMPLETE"},
		{"javascript link", HomeInput{CTA: &CTA{Label: "Shop", Href: "javascript:alert(1)"}}, "", "BAD_LINK"},
		{"protocol relative link", HomeInput{CTA: &CTA{Label: "Shop", Href: "//evil.com"}}, "", "BAD_LINK"},
		{"focus 101", HomeInput{Hero: &HeroInput{AssetID: goodID, Focus: &Focus{X: 101, Y: 0}}}, "home.hero.focus", ""},
		{"bad asset id", HomeInput{Hero: &HeroInput{AssetID: "nope"}}, "home.hero.asset_id", ""},
	}
	for _, c := range cases {
		_, _, bad, p := checkHome(c.in)
		if c.badKey != "" {
			if _, ok := bad[c.badKey]; !ok {
				t.Errorf("%s: want a problem on %s, got %v", c.name, c.badKey, bad)
			}
		} else if c.problem == "" && len(bad) > 0 {
			t.Errorf("%s: unexpected problems %v", c.name, bad)
		}
		if c.problem != "" && (p == nil || !strings.Contains(p.Error(), "")) {
			t.Errorf("%s: want problem %s", c.name, c.problem)
		}
	}
}

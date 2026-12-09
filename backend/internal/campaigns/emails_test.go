package campaigns

import (
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func TestCheckEmail(t *testing.T) {
	ok := EmailInput{Subject: "First look", Body: "{first_name}, the new hat is here.", ButtonLabel: "See it", ButtonPath: "/shop"}
	tests := []struct {
		name  string
		edit  func(*EmailInput)
		field string // "" means no problem
	}{
		{"a good email", func(*EmailInput) {}, ""},
		{"no button at all", func(e *EmailInput) { e.ButtonLabel, e.ButtonPath = "", "" }, ""},
		{"no subject", func(e *EmailInput) { e.Subject = "  " }, "subject"},
		{"subject too long", func(e *EmailInput) { e.Subject = strings.Repeat("a", MaxSubject+1) }, "subject"},
		{"subject on two lines", func(e *EmailInput) { e.Subject = "a\nb" }, "subject"},
		{"another detail in the subject", func(e *EmailInput) { e.Subject = "Hi {city}" }, "subject"},
		{"no body", func(e *EmailInput) { e.Body = "" }, "body"},
		{"body too long", func(e *EmailInput) { e.Body = strings.Repeat("a", MaxBody+1) }, "body"},
		{"another detail in the body", func(e *EmailInput) { e.Body = "{last_name}, hello" }, "body"},
		{"first name in a link address", func(e *EmailInput) { e.Body = "[see](https://norave.in/{first_name})" }, "body"},
		{"a hidden direction mark", func(e *EmailInput) { e.Body = "hello \u202e" }, "body"},
		{"label without a page", func(e *EmailInput) { e.ButtonPath = "" }, "button_path"},
		{"page without a label", func(e *EmailInput) { e.ButtonLabel = "" }, "button_label"},
		{"a detail in the label", func(e *EmailInput) { e.ButtonLabel = "{first_name}" }, "button_label"},
		{"another site", func(e *EmailInput) { e.ButtonPath = "//evil.example" }, "button_path"},
		{"a backslash host", func(e *EmailInput) { e.ButtonPath = "/\\evil.example" }, "button_path"},
		{"a full address", func(e *EmailInput) { e.ButtonPath = "https://norave.in/shop" }, "button_path"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := ok
			tt.edit(&in)
			_, bad := checkEmail(in)
			if tt.field == "" && len(bad) != 0 {
				t.Fatalf("want no problem, got %v", bad)
			}
			if tt.field != "" && bad[tt.field] == "" {
				t.Fatalf("want a problem on %s, got %v", tt.field, bad)
			}
		})
	}
	clean, _ := checkEmail(EmailInput{Subject: "  First look ", Body: "Hi", ButtonPath: " /shop "})
	if clean.Subject != "First look" || clean.ButtonPath != "/shop" {
		t.Errorf("not trimmed: %+v", clean)
	}
}

func TestDefaults(t *testing.T) {
	c := dbq.GetCampaignRow{Title: "Winter Barn Edit", Offer: "  Ten percent off the belts.  "}
	d := defaults(c, nil)
	if d.Subject != "Winter Barn Edit" || !strings.HasPrefix(d.Body, "{first_name},\n\nTen percent off the belts.\n\n") || d.ButtonPath != "/shop" {
		t.Errorf("no pieces: %+v", d)
	}
	d = defaults(dbq.GetCampaignRow{Title: "New"}, []dbq.ListCampaignProductsRow{{Slug: "the-ranger"}})
	if !strings.Contains(d.Body, "There is something new at NORAVÉ.") || d.ButtonLabel != "See the piece" || d.ButtonPath != "/products/the-ranger" {
		t.Errorf("one piece: %+v", d)
	}
	if _, bad := checkEmail(d); len(bad) != 0 {
		t.Errorf("the defaults do not pass the checks: %v", bad)
	}
	if strings.Contains(d.Body, "—") {
		t.Error("the default words hold an em dash")
	}
}

// Step 15g: an email carries the campaign's 16:9 thumbnail at the width it shows sharp, never another shape; no
// thumbnail, no picture.
func TestThumbPicture(t *testing.T) {
	alt := "Two belts on oak"
	variants := []byte(`[{"ratio":"orig","width":960,"key":"media/a/v1/orig/960.webp"},
		{"ratio":"16x9","width":640,"key":"media/a/v1/16x9/640.webp"},
		{"ratio":"16x9","width":960,"key":"media/a/v1/16x9/960.webp"},
		{"ratio":"16x9","width":1920,"key":"media/a/v1/16x9/1920.webp"}]`)
	if got := thumbPicture(variants, &alt, "Spring"); got != (picture{Key: "media/a/v1/16x9/960.webp", Alt: alt}) {
		t.Errorf("picture = %+v", got)
	}
	blank := " "
	if got := thumbPicture(variants, &blank, "Spring"); got.Alt != "Spring" {
		t.Errorf("no description: %+v", got)
	}
	if got := thumbPicture(nil, nil, "Spring"); got != (picture{}) {
		t.Errorf("no thumbnail = %+v", got)
	}
	if got := thumbPicture([]byte(`[{"ratio":"orig","width":960,"key":"media/a/v1/orig/960.webp"}]`), &alt, "Spring"); got.Key != "" {
		t.Errorf("a picture of another shape was used: %+v", got)
	}
}

func TestWithCode(t *testing.T) {
	works := &Discount{Code: "WINTER10", Works: true}
	tests := []struct {
		name, path string
		d          *Discount
		want       string
	}{
		{"no discount", "/shop", nil, "/shop"},
		{"a code that does not work", "/shop", &Discount{Code: "OLD", Works: false}, "/shop"},
		{"no button", "", works, ""},
		{"a plain page", "/shop", works, "/shop?code=WINTER10"},
		{"a page with its own query", "/shop?size=9", works, "/shop?code=WINTER10&size=9"},
		{"a code already there is replaced", "/shop?code=OTHER", works, "/shop?code=WINTER10"},
		{"too long for the store stays as it is", "/" + strings.Repeat("a", MaxButtonPath-5), works, "/" + strings.Repeat("a", MaxButtonPath-5)},
	}
	for _, tt := range tests {
		if got := withCode(tt.path, tt.d); got != tt.want {
			t.Errorf("%s: withCode(%q) = %q, want %q", tt.name, tt.path, got, tt.want)
		}
	}
}

func TestDiscountOf(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	yes, no := true, false
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	id, code := "d1", "WINTER10"
	tests := []struct {
		name   string
		row    dbq.GetCampaignRow
		want   string
		works  bool
		isNone bool
	}{
		{"none", dbq.GetCampaignRow{}, "", false, true},
		{"on", dbq.GetCampaignRow{DiscountID: &id, DiscountCode: &code, DiscountActive: &yes}, "on", true, false},
		{"switched off", dbq.GetCampaignRow{DiscountID: &id, DiscountCode: &code, DiscountActive: &no}, "off", false, false},
		{"ended", dbq.GetCampaignRow{DiscountID: &id, DiscountCode: &code, DiscountActive: &yes, DiscountEndsAt: &past}, "ended", false, false},
		{"ends later", dbq.GetCampaignRow{DiscountID: &id, DiscountCode: &code, DiscountActive: &yes, DiscountEndsAt: &future}, "on", true, false},
		{"not started", dbq.GetCampaignRow{DiscountID: &id, DiscountCode: &code, DiscountActive: &yes, DiscountStartsAt: &future}, "not_started", false, false},
	}
	for _, tt := range tests {
		d := discountOf(tt.row, now)
		if tt.isNone {
			if d != nil {
				t.Errorf("%s: %+v, want none", tt.name, d)
			}
			continue
		}
		if d == nil || d.State != tt.want || d.Works != tt.works || d.Code != code {
			t.Errorf("%s: %+v, want state %s works %v", tt.name, d, tt.want, tt.works)
		}
	}
}

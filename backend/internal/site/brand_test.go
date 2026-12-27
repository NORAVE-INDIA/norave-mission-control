package site

import (
	"reflect"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

func TestCheckBrand(t *testing.T) {
	tests := []struct {
		name string
		in   Brand
		bad  map[string]string // field -> part of the message
	}{
		{"name and line", Brand{" NORAVE ", "ESTD 2026"}, nil},
		{"no line", Brand{"NORAVE", ""}, nil},
		{"no name", Brand{"  ", "ESTD 2026"}, map[string]string{"brand.name": "Give the store its name"}},
		{"name too long", Brand{strings.Repeat("a", maxBrandName+1), ""}, map[string]string{"brand.name": "30 characters"}},
		{"line too long", Brand{"NORAVE", strings.Repeat("a", maxTagline+1)}, map[string]string{"brand.tagline": "40 characters"}},
		{"special characters", Brand{"NOR\u0007AVE", ""}, map[string]string{"brand.name": "special characters"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, bad := checkBrand(tt.in)
			for f, says := range tt.bad {
				if !strings.Contains(bad[f], says) {
					t.Errorf("%s = %q, want it to say %q (all: %v)", f, bad[f], says, bad)
				}
			}
			if tt.bad == nil {
				if len(bad) > 0 {
					t.Fatalf("refused: %v", bad)
				}
				if out["name"] != strings.TrimSpace(tt.in.Name) || out["tagline"] != tt.in.Tagline {
					t.Errorf("stored %v", out)
				}
			}
		})
	}
}

func TestCheckContact(t *testing.T) {
	asks := []catalog.Question{{Question: "Do you deliver?", Answer: "Yes."}}
	tests := []struct {
		name string
		in   Contact
		bad  map[string]string
	}{
		{"nothing yet", Contact{Questions: []catalog.Question{}}, nil},
		{"care only", Contact{Email: "care@example.com", Phone: "+91 98765 43210", Hours: "Monday to Saturday, 10 AM to 6 PM IST", Questions: []catalog.Question{}}, nil},
		{"care and questions", Contact{Email: "care@example.com", Questions: asks}, nil},
		{"bad email", Contact{Email: "norave at gmail"}, map[string]string{"contact.email": "email address"}},
		{"bad phone", Contact{Phone: "call me"}, map[string]string{"contact.phone": "8 to 15 digits"}},
		{"short phone", Contact{Phone: "12345"}, map[string]string{"contact.phone": "8 to 15 digits"}},
		{"hours too long", Contact{Hours: strings.Repeat("a", maxHours+1)}, map[string]string{"contact.hours": "80 characters"}},
		{"a question with no answer", Contact{Questions: []catalog.Question{{Question: "Do you deliver?"}}}, map[string]string{"contact.questions.0.answer": "Write the answer"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, bad := checkContact(tt.in)
			for f, says := range tt.bad {
				if !strings.Contains(bad[f], says) {
					t.Errorf("%s = %q, want it to say %q (all: %v)", f, bad[f], says, bad)
				}
			}
			if tt.bad == nil {
				if len(bad) > 0 {
					t.Fatalf("refused: %v", bad)
				}
				if got := contactOf(map[string]any{"contact": out}); !reflect.DeepEqual(got, tt.in) {
					t.Errorf("read back %+v, want %+v", got, tt.in)
				}
			}
		})
	}
}

func TestContactReadinessAndPage(t *testing.T) {
	codes := func(c Contact) string {
		out := []string{}
		for _, i := range contactReadiness(c) {
			if i.Level != levelWarning {
				t.Errorf("%s should be advice, is %s", i.Code, i.Level)
			}
			out = append(out, i.Code)
		}
		return strings.Join(out, " ")
	}
	if got := codes(Contact{}); got != "NO_CARE_EMAIL" {
		t.Errorf("empty: %s", got)
	}
	if got := codes(Contact{Email: "a@b.co"}); got != "" {
		t.Errorf("with an email: %s", got)
	}
	if (Contact{}).hasPage() || !(Contact{Email: "a@b.co"}).hasPage() {
		t.Error("the contact page is there once there is a customer care email")
	}
	p := pages{contact: true}
	for _, href := range []string{"/contact", "/contact#care", "/contact#grievance-officer", "/contact?x=1#top", "/contact/"} {
		if live, err := p.live(t.Context(), href); err != nil || !live {
			t.Errorf("%s should be live: %v %v", href, live, err)
		}
	}
	if live, _ := (pages{}).live(t.Context(), "/contact"); live {
		t.Error("an empty contact page is not on the store")
	}
}

func TestBrandFlat(t *testing.T) {
	out := map[string]any{}
	brandFlat(Brand{"NORAVE", "ESTD 2026"}, Contact{Email: "a@b.co", Questions: []catalog.Question{{Question: "Q?", Answer: "A."}}}, out)
	if out["brand_name"] != "NORAVE" || out["brand_tagline"] != "ESTD 2026" || out["contact_email"] != "a@b.co" || out["contact_questions"] != "Q? A." {
		t.Errorf("flat: %v", out)
	}
}

// A document saved before the questions shows the store's own, an emptied list stays empty, and a grievance officer kept
// from before is ignored.
func TestContactQuestionsRead(t *testing.T) {
	old := contactOf(map[string]any{"contact": map[string]any{"email": "a@b.co", "grievance": map[string]any{"name": "Asha Rao", "email": "g@b.co"}}})
	if len(old.Questions) == 0 || !reflect.DeepEqual(old.Questions, SiteDefaults.Contact.Questions) {
		t.Errorf("never set: %v", old.Questions)
	}
	if got := contactOf(map[string]any{"contact": map[string]any{"questions": []any{}}}); len(got.Questions) != 0 {
		t.Errorf("emptied: %v", got.Questions)
	}
	if out, _ := checkContact(Contact{Email: "a@b.co"}); out["questions"] != nil {
		t.Error("a page that sends no questions leaves the store's own")
	}
}

// Printed papers take the brand from the published site: NORAVÉ, with its accent, even before anything is published.
func TestBrandName(t *testing.T) {
	for _, tt := range []struct {
		name    string
		payload string
		want    string
	}{
		{"published", `{"brand":{"name":"NORAVÉ","tagline":""}}`, "NORAVÉ"},
		{"renamed", `{"brand":{"name":"  Atelier X "}}`, "Atelier X"},
		{"nothing published", ``, "NORAVÉ"},
		{"empty name", `{"brand":{"name":"  "}}`, "NORAVÉ"},
		{"not JSON", `{`, "NORAVÉ"},
	} {
		if got := BrandName([]byte(tt.payload)); got != tt.want {
			t.Errorf("%s: BrandName = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestTitleRoom(t *testing.T) {
	if got := TitleRoom([]byte(`{"seo":{"title_template":"%s | NORAVÉ"}}`)); got != 51 {
		t.Errorf("room = %d, want 51", got)
	}
	if got := TitleRoom(nil); got != 51 {
		t.Errorf("no site yet reads the house pattern: %d", got)
	}
}

package site

import (
	"strings"
	"testing"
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
	officer := Grievance{Name: "Asha Rao", Designation: "Proprietor", Email: "care@example.com"}
	tests := []struct {
		name string
		in   Contact
		bad  map[string]string
	}{
		{"nothing yet", Contact{}, nil},
		{"care only", Contact{Email: "care@example.com", Phone: "+91 98765 43210", Hours: "Monday to Saturday, 10 AM to 6 PM IST"}, nil},
		{"care and officer", Contact{Email: "care@example.com", Grievance: officer}, nil},
		{"bad email", Contact{Email: "norave at gmail"}, map[string]string{"contact.email": "email address"}},
		{"bad phone", Contact{Phone: "call me"}, map[string]string{"contact.phone": "8 to 15 digits"}},
		{"short phone", Contact{Phone: "12345"}, map[string]string{"contact.phone": "8 to 15 digits"}},
		{"hours too long", Contact{Hours: strings.Repeat("a", maxHours+1)}, map[string]string{"contact.hours": "80 characters"}},
		{"half an officer", Contact{Grievance: Grievance{Name: "Asha Rao"}}, map[string]string{
			"contact.grievance.designation": "designation", "contact.grievance.email": "email",
		}},
		{"officer with a bad email", Contact{Grievance: Grievance{Name: "A", Designation: "B", Email: "nope"}}, map[string]string{"contact.grievance.email": "email address"}},
		{"officer with a bad phone", Contact{Grievance: Grievance{Name: "A", Designation: "B", Email: "a@b.co", Phone: "x"}}, map[string]string{"contact.grievance.phone": "8 to 15"}},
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
				if got := contactOf(map[string]any{"contact": out}); got != tt.in {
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
	if got := codes(Contact{}); got != "NO_CARE_EMAIL NO_GRIEVANCE_OFFICER" {
		t.Errorf("empty: %s", got)
	}
	full := Contact{Email: "a@b.co", Grievance: Grievance{Name: "A", Designation: "B", Email: "a@b.co"}}
	if got := codes(full); got != "" {
		t.Errorf("full: %s", got)
	}
	if (Contact{}).hasPage() || !(Contact{Email: "a@b.co"}).hasPage() || !(Contact{Grievance: Grievance{Designation: "Grievance Officer", Email: "g@b.co"}}).hasPage() {
		t.Error("the contact page has something to show once there is an email or an officer's email")
	}
	// The owner's choice: an officer by title and email, no name. It saves, and the check names the gap.
	noName := Contact{Email: "a@b.co", Grievance: Grievance{Designation: "Grievance Officer", Email: "g@b.co"}}
	if _, bad := checkContact(noName); len(bad) > 0 {
		t.Errorf("an officer with no name should save: %v", bad)
	}
	if got := codes(noName); got != "NO_GRIEVANCE_NAME" {
		t.Errorf("no name: %s", got)
	}
	if _, bad := checkContact(Contact{Grievance: Grievance{Name: "A"}}); bad["contact.grievance.email"] == "" || bad["contact.grievance.designation"] == "" {
		t.Errorf("a name alone still needs the title and email: %v", bad)
	}
	p := pages{contact: true}
	for _, href := range []string{"/contact", "/contact#care", "/contact/"} {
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
	brandFlat(Brand{"NORAVE", "ESTD 2026"}, Contact{Email: "a@b.co", Grievance: Grievance{Name: "A", Designation: "B", Email: "a@b.co"}}, out)
	if out["brand_name"] != "NORAVE" || out["brand_tagline"] != "ESTD 2026" || out["contact_email"] != "a@b.co" || out["grievance"] != "A, B, a@b.co" {
		t.Errorf("flat: %v", out)
	}
}

func TestOfficerLink(t *testing.T) {
	careOnly := pages{contact: true}
	if live, _ := careOnly.live(t.Context(), "/contact#grievance-officer"); live {
		t.Error("a link to the officer needs an officer on the page")
	}
	if live, _ := careOnly.live(t.Context(), "/contact?x=1#top"); !live {
		t.Error("other links to the contact page are live once it has details")
	}
	if live, _ := (pages{contact: true, officer: true}).live(t.Context(), "/contact#grievance-officer"); !live {
		t.Error("with an officer the link lands")
	}
}

func TestOfficerLinkWithEmailOnly(t *testing.T) {
	// The owner's choice: an officer by title and email, no name. Links to their block on the contact page land.
	c := Contact{Grievance: Grievance{Designation: "Grievance Officer", Email: "g@b.co"}}
	p := pages{contact: c.hasPage(), officer: c.Grievance.Email != ""}
	if live, err := p.live(t.Context(), "/contact#grievance-officer"); err != nil || !live {
		t.Fatalf("an email only officer should be linkable: %v %v", live, err)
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

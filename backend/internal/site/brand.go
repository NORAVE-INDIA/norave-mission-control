package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Brand and contact details (S6f): the store's name and the small line under its wordmark, how shoppers reach
// customer care, and the grievance officer the e-commerce rules ask every online seller to name. All plain text,
// edited in Mission Control and published with the rest of the site. The store shows the name and line in its
// header and footer, and the rest on its contact page (store frontend app/contact).

// Limits of the brand and contact details. To change one, change its line.
const (
	maxBrandName   = 30
	maxTagline     = 40
	maxHours       = 80
	maxPersonName  = 60
	maxDesignation = 60
)

// Brand is the store's name and the small line under its wordmark.
type Brand struct {
	Name    string `json:"name"`
	Tagline string `json:"tagline"`
}

// Grievance is the grievance officer: who handles complaints, with their role and how to reach them.
type Grievance struct {
	Name        string `json:"name"`
	Designation string `json:"designation"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
}

// Contact is how shoppers reach the store: customer care and the grievance officer.
type Contact struct {
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	Hours     string    `json:"hours"`
	Grievance Grievance `json:"grievance"`
}

// hasPage says whether the store's contact page has something to show, so links to it can be switched on.
func (c Contact) hasPage() bool { return c.Email != "" || c.Grievance.Email != "" }

// checkBrand validates the name and line a person typed and returns them as the payload stores them.
func checkBrand(in Brand) (map[string]any, map[string]string) {
	bad := map[string]string{}
	name := cleanLine(in.Name, maxBrandName, "brand.name", "name", bad)
	if name == "" && bad["brand.name"] == "" {
		bad["brand.name"] = "Give the store its name."
	}
	tagline := cleanLine(in.Tagline, maxTagline, "brand.tagline", "line", bad)
	return map[string]any{"name": name, "tagline": tagline}, bad
}

// checkEmail and checkPhone read an optional address or number, refusing one that cannot be used.
func checkEmail(raw, field string, bad map[string]string) string {
	v := strings.TrimSpace(raw)
	if v != "" && !catalog.ValidEmail(v) {
		bad[field] = "Use an email address like care@example.com."
	}
	return v
}

func checkPhone(raw, field string, bad map[string]string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	v, ok := catalog.NormalizePhone(raw)
	if !ok {
		bad[field] = "Use a phone number of 8 to 15 digits, like +91 98765 43210."
	}
	return v
}

// checkContact validates customer care and the grievance officer. Once any of the officer is filled in, the
// designation and email are needed too. The name may stay empty (owner, 16 Nov 2026: the partners share the role),
// which the readiness check names as a gap in the e-commerce rules.
func checkContact(in Contact) (map[string]any, map[string]string) {
	bad := map[string]string{}
	email := checkEmail(in.Email, "contact.email", bad)
	phone := checkPhone(in.Phone, "contact.phone", bad)
	hours := cleanLine(in.Hours, maxHours, "contact.hours", "hours", bad)
	g := in.Grievance
	gName := cleanLine(g.Name, maxPersonName, "contact.grievance.name", "name", bad)
	gRole := cleanLine(g.Designation, maxDesignation, "contact.grievance.designation", "designation", bad)
	gEmail := checkEmail(g.Email, "contact.grievance.email", bad)
	gPhone := checkPhone(g.Phone, "contact.grievance.phone", bad)
	if gName != "" || gRole != "" || gEmail != "" || gPhone != "" {
		for field, v := range map[string]string{"designation": gRole, "email": gEmail} {
			if v == "" && bad["contact.grievance."+field] == "" {
				bad["contact.grievance."+field] = fmt.Sprintf("Add the grievance officer's %s, or clear the officer.", field)
			}
		}
	}
	return map[string]any{
		"email": email, "phone": phone, "hours": hours,
		"grievance": map[string]any{"name": gName, "designation": gRole, "email": gEmail, "phone": gPhone},
	}, bad
}

// BrandName is the brand as the store shows it (NORAVÉ), from a published site payload; the starter's name when
// nothing is published yet. Printed papers (the invoice) take the brand from here, never the GST trade name.
// PublishedBrand is the brand name on the published site (Brand and site), for printed papers and downloads; the
// starter's before anything is published.
func PublishedBrand(ctx context.Context, q *dbq.Queries) (string, error) {
	s, err := q.GetPublishedSite(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("read the brand name: %w", err)
	}
	return BrandName(s.Payload), nil
}

func BrandName(payload []byte) string {
	var doc map[string]any
	if json.Unmarshal(payload, &doc) == nil {
		if n := strings.TrimSpace(brandOf(doc).Name); n != "" {
			return n
		}
	}
	return brandOf(Starter()).Name
}

// TitleRoom is how many letters a page's own search title may have (60) once the store adds the ending of its title
// pattern ("%s | NORAVÉ" adds 9), read from a published payload. The AI writer keeps to it (Phase 2).
func TitleRoom(payload []byte) int {
	var doc map[string]any
	tmpl := "%s | NORAVÉ"
	if json.Unmarshal(payload, &doc) == nil {
		if t := strings.TrimSpace(seoOf(doc).TitleTemplate); strings.Contains(t, pagePlaceholder) {
			tmpl = t
		}
	}
	room := maxSEOTitle - (utf8.RuneCountInString(tmpl) - utf8.RuneCountInString(pagePlaceholder))
	return max(room, 20)
}

// brandOf and contactOf read a payload as the editor shows it.
func brandOf(payload map[string]any) Brand {
	b, _ := payload["brand"].(map[string]any)
	return Brand{Name: str(b["name"]), Tagline: str(b["tagline"])}
}

func contactOf(payload map[string]any) Contact {
	c, _ := payload["contact"].(map[string]any)
	g, _ := c["grievance"].(map[string]any)
	return Contact{
		Email: str(c["email"]), Phone: str(c["phone"]), Hours: str(c["hours"]),
		Grievance: Grievance{Name: str(g["name"]), Designation: str(g["designation"]), Email: str(g["email"]), Phone: str(g["phone"])},
	}
}

// brandFlat adds the brand and contact details as readable fields for the history and the diff.
func brandFlat(b Brand, c Contact, out map[string]any) {
	out["brand_name"], out["brand_tagline"] = b.Name, b.Tagline
	out["contact_email"], out["contact_phone"], out["contact_hours"] = c.Email, c.Phone, c.Hours
	g := c.Grievance
	parts := []string{}
	for _, v := range []string{g.Name, g.Designation, g.Email, g.Phone} {
		if v != "" {
			parts = append(parts, v)
		}
	}
	out["grievance"] = strings.Join(parts, ", ")
}

// contactReadiness is advice, not a block: a store with no way to write to it, or no grievance officer, can still
// publish while it is being set up.
func contactReadiness(c Contact) []Item {
	out := []Item{}
	if c.Email == "" {
		out = append(out, Item{"NO_CARE_EMAIL", "Add a customer care email so shoppers can write to you.", "contact", levelWarning})
	}
	switch {
	case c.Grievance.Email == "":
		out = append(out, Item{"NO_GRIEVANCE_OFFICER", "Add the grievance officer's email. The e-commerce rules ask for one before you sell.", "contact", levelWarning})
	case c.Grievance.Name == "":
		out = append(out, Item{"NO_GRIEVANCE_NAME", "The grievance officer has no name. The e-commerce rules ask for one; the store shows the title and email only.", "contact", levelWarning})
	}
	return out
}

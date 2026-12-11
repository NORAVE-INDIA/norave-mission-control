package tools

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoicepdf"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// The visiting card (Phase 17d2): the person's lines, made into a print PDF or a PNG of a side. The
// brand comes from Brand and site (NORAVÉ), never typed. The portal's card also had a city and "Available on
// Amazon.in"; the no location rule keeps the city off, and the store's address takes Amazon's place.

// CardInput is what the person types.
type CardInput struct {
	Name      string `json:"name" validate:"max=200"`
	Title     string `json:"title" validate:"max=200"`
	Subtext   string `json:"subtext" validate:"max=200"`
	Tagline   string `json:"tagline" validate:"max=200"`
	Phone     string `json:"phone" validate:"max=200"`
	Email     string `json:"email" validate:"max=200"`
	Shop      string `json:"shop" validate:"max=200"`
	Instagram string `json:"instagram" validate:"max=200"`
}

// The most each line holds and still fits the card; only the name must be there.
var cardLines = []struct {
	key, label string
	max        int
	get        func(*CardInput) *string
}{
	{"name", "The name", 32, func(c *CardInput) *string { return &c.Name }},
	{"title", "The title", 28, func(c *CardInput) *string { return &c.Title }},
	{"subtext", "The line under the brand", 24, func(c *CardInput) *string { return &c.Subtext }},
	{"tagline", "The tagline", 28, func(c *CardInput) *string { return &c.Tagline }},
	{"phone", "The phone", 20, func(c *CardInput) *string { return &c.Phone }},
	{"email", "The email", 40, func(c *CardInput) *string { return &c.Email }},
	{"shop", "The shop address", 28, func(c *CardInput) *string { return &c.Shop }},
	{"instagram", "The Instagram handle", 28, func(c *CardInput) *string { return &c.Instagram }},
}

var (
	cardEmail = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	cardPhone = regexp.MustCompile(`^\+?[0-9 ()]+$`)
)

// CleanCard tidies the lines and checks each fits, saying which and why in the person's words.
func CleanCard(in CardInput) (CardInput, error) {
	bad := map[string]string{}
	for _, l := range cardLines {
		p := l.get(&in)
		*p = strings.Join(strings.Fields(*p), " ")
		switch v := *p; {
		case utf8.RuneCountInString(v) > l.max:
			bad[l.key] = l.label + " is too long for the card. Keep it to " + strconv.Itoa(l.max) + " letters."
		case strings.ContainsAny(v, "–—<>") || strings.Contains(v, "--"):
			bad[l.key] = l.label + " has a mark the card does not use. Use a comma or two words instead."
		case !invoicepdf.CardCanPrint(v, l.key == "name"):
			bad[l.key] = l.label + " has a letter the card's type cannot print, an emoji perhaps. Please take it out."
		}
	}
	if in.Name == "" {
		bad["name"] = "Type the name for the card."
	}
	if in.Email != "" && bad["email"] == "" && !cardEmail.MatchString(in.Email) {
		bad["email"] = "Use an email address like care@example.com."
	}
	if in.Phone != "" && bad["phone"] == "" && (!cardPhone.MatchString(in.Phone) || len(digitsOf(in.Phone)) < 8) {
		bad["phone"] = "Use a phone number with at least 8 digits, like +91 98765 43210."
	}
	if in.Instagram != "" && bad["instagram"] == "" && !strings.HasPrefix(in.Instagram, "@") {
		bad["instagram"] = "Start the handle with @, like @norave.india."
	}
	if len(bad) > 0 {
		return in, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the card.", Fields: bad}
	}
	return in, nil
}

func digitsOf(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// CardDefaults is where the form starts: the person's name, and the brand's line, contact and Instagram from Brand
// and site, with the store's address as the shop.
func CardDefaults(f site.CardFacts, name, store string) CardInput {
	subtext := f.Subtext
	if subtext == "" {
		subtext = "ESTD 2026" // the decided lockup's line (2026-11-09) when Brand and site leaves it empty
	}
	phone := f.Phone
	if phone == "" {
		// The existing visiting-card number, approved as the fallback by the owner on 12 Dec 2026.
		phone = "+91 78885 97199"
	}
	shop := ""
	if u, err := url.Parse(store); err == nil {
		shop = strings.TrimPrefix(u.Host, "www.")
	}
	return CardInput{Name: name, Title: "Team member", Subtext: subtext, Tagline: "Western Couture", Phone: phone, Email: f.Email, Shop: shop, Instagram: f.Instagram}
}

// CardFile makes the card: "pdf" both sides for the print shop, "front" or "back" one side as a PNG.
func CardFile(brand string, in CardInput, format string) (File, error) {
	in, err := CleanCard(in)
	if err != nil {
		return File{}, err
	}
	c := invoicepdf.Card{Brand: brand, Subtext: in.Subtext, Tagline: in.Tagline, Name: in.Name, Title: in.Title,
		Phone: in.Phone, Email: in.Email, Shop: in.Shop, Instagram: in.Instagram}
	base := "norave-visiting-card-" + slug(in.Name, "card")
	switch format {
	case "pdf", "":
		b, err := invoicepdf.RenderCardPDF(c)
		return File{Name: base + ".pdf", Type: "application/pdf", Bytes: b}, err
	case "front", "back":
		b, err := invoicepdf.RenderCardPNG(c, format)
		return File{Name: base + "-" + format + ".png", Type: "image/png", Bytes: b}, err
	default:
		return File{}, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Choose the print PDF, the front or the back."}
	}
}

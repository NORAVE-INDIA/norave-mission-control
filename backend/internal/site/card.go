package site

import (
	"encoding/json"
	"net/url"
	"strings"
)

// CardFacts is what the visiting card starts from (Phase 17d2), read from a published site payload: the brand and its
// line (NORAVÉ, ESTD 2026), the contact email and phone, and the Instagram handle from the footer's link.
type CardFacts struct {
	Brand, Subtext, Email, Phone, Instagram string
}

// ReadCardFacts reads CardFacts from a published payload; the starter's brand and line when nothing is published.
func ReadCardFacts(payload []byte) CardFacts {
	var doc map[string]any
	if json.Unmarshal(payload, &doc) != nil || doc == nil {
		doc = Starter()
	}
	b, c := brandOf(doc), contactOf(doc)
	out := CardFacts{Brand: BrandName(payload), Subtext: b.Tagline, Email: c.Email, Phone: c.Phone}
	for _, s := range footerOf(doc).Social {
		if s.Network != "instagram" {
			continue
		}
		if u, err := url.Parse(s.Href); err == nil {
			if handle := strings.Trim(u.Path, "/"); handle != "" && !strings.Contains(handle, "/") {
				out.Instagram = "@" + handle
			}
		}
		break
	}
	return out
}

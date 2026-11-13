package site

import (
	"context"
	"fmt"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The menu (S6f): the links across the top of every store page, edited in Mission Control and published with the
// rest of the site. Each link works like a footer link: its text stays plain, it leads to a store page or an
// https address, and it can wait switched off until its page is on the store. The store leaves switched off
// links out (store backend internal/site/pgsource.go).

// Limits of the menu. To change one, change its line.
const (
	maxNavLinks = 6
	maxNavLabel = 24
)

// checkNav validates the menu a person typed and returns it as the payload stores it.
func checkNav(in []FooterLink) ([]any, map[string]string) {
	bad := map[string]string{}
	if len(in) > maxNavLinks {
		bad["nav"] = fmt.Sprintf("Keep the menu to %d links.", maxNavLinks)
	}
	out := make([]any, 0, len(in))
	for i, l := range in {
		f := fmt.Sprintf("nav.%d", i)
		label := cleanLine(l.Label, maxNavLabel, f+".label", "link text", bad)
		href := strings.TrimSpace(l.Href)
		if label == "" && bad[f+".label"] == "" {
			bad[f+".label"] = "Give the link its text."
		}
		if !validLink(href) {
			bad[f+".href"] = "Use a page on this store like /products/classic-leather-belt or an https address."
		}
		out = append(out, map[string]any{"label": label, "href": href, "hidden": !l.On})
	}
	return out, bad
}

// navOf reads the menu of a payload as the editor shows it. A link saved without the switch is on, as the store
// shows it.
func navOf(payload map[string]any) []FooterLink {
	out := []FooterLink{}
	list, _ := payload["nav"].([]any)
	for _, raw := range list {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		hidden, _ := m["hidden"].(bool)
		out = append(out, FooterLink{Label: str(m["label"]), Href: str(m["href"]), On: !hidden})
	}
	return out
}

// navFlat adds the menu as one readable field for the history and the diff.
func navFlat(nav []FooterLink, out map[string]any) {
	lines := make([]string, 0, len(nav))
	for _, l := range nav {
		state := ""
		if !l.On {
			state = " (off)"
		}
		lines = append(lines, fmt.Sprintf("%s %s%s", l.Label, l.Href, state))
	}
	out["nav"] = strings.Join(lines, "\n")
}

// navReadiness lists the menu links that are on but lead to a page that is not on the store, so they are switched
// off or fixed before publishing.
func navReadiness(ctx context.Context, q *dbq.Queries, nav []FooterLink) ([]Item, error) {
	out := []Item{}
	for _, l := range nav {
		if !l.On {
			continue
		}
		live, err := storePageLive(ctx, q, l.Href)
		if err != nil {
			return nil, err
		}
		if !live {
			out = append(out, Item{"NAV_LINK_MISSING", fmt.Sprintf("The menu link %q leads to %s, which is not on the store. Switch it off or change the page.", l.Label, l.Href), "menu", levelRequired})
		}
	}
	return out, nil
}

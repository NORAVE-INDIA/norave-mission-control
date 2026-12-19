package app

import (
	"sort"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/mcp"
)

// noToolOnPurpose is every signed in route that has neither a tool nor how to steps, and why. Anything new must get
// one of the three, so an app is never left with no answer for a screen.
var noToolOnPurpose = map[string]string{
	"GET /mcp/connect":                "the NORAVÉ Connect page itself, where the person lets an app in",
	"POST /mcp/connect":               "the NORAVÉ Connect page itself",
	"POST /mcp/connect/deny":          "the NORAVÉ Connect page itself",
	"POST /mcp/approvals/check":       "the approval page the person opens for a step that needs their fresh code",
	"POST /mcp/approvals/approve":     "the approval page itself",
	"POST /mcp/approvals/cancel":      "the approval page itself",
	"POST /news/seen":                 "a screen's own Blinking Dot; mark_news_seen covers marking all seen",
	"POST /news/looked":               "a screen's own Blinking Dot as the person scrolls",
	"POST /news/forget":               "a screen's own Blinking Dot",
	"POST /orders/{}/pack":            "one order packed; pack_orders does the same for one or many",
	"GET /products/{}/versions/{}":    "one old version's words for the compare view; get_product lists versions and restore_version brings one back",
	"GET /collections/{}/versions/{}": "one old version's words for the compare view; get_collection lists versions and restore_version brings one back",
	"PUT /trending/products/{}":       "one product's trending place; update_trending sets the whole list",
	"POST /barcodes/inhouse":          "the whole catalogue's house barcodes at once; assign_barcode gives one product its barcode",
	"GET /people/{}/photo":            "a shopper's own photo as an image for their sheet; get_person gives their picture choice and about you",
}

// onlyWithADatabase are routes wired only when the app has a database, so the walk here (with none) never sees them.
var onlyWithADatabase = map[string]bool{"GET /system/jobs": true, "GET /system/services": true}

func TestEveryRouteHasAToolOrSteps(t *testing.T) {
	covered := mcp.CoveredRoutes()
	routes := routeRights(t)
	var missing []string
	for r := range routes {
		k := mcp.CoverKey(r)
		_, tool := covered[k]
		_, why := noToolOnPurpose[k]
		switch {
		case tool && why:
			t.Errorf("%s has a tool or steps (%s), so take it out of noToolOnPurpose", r, covered[k])
		case !tool && !why:
			missing = append(missing, r)
		}
	}
	sort.Strings(missing)
	for _, r := range missing {
		t.Errorf("%s has no MCP tool and no how to steps: add it to a card's Covers, a how to entry's routes, or noToolOnPurpose with the reason", r)
	}
	keys := map[string]bool{}
	for r := range routes {
		keys[mcp.CoverKey(r)] = true
	}
	for k := range noToolOnPurpose {
		if !keys[k] {
			t.Errorf("noToolOnPurpose lists %s, which is no longer a route", k)
		}
	}
	for k, by := range covered {
		if !keys[k] && !onlyWithADatabase[k] {
			t.Errorf("%s claims %s, which is no longer a route", by, k)
		}
	}
}

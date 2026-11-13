package site

import (
	"context"
	"fmt"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The announcement bar (S6f): one line above the store's top bar, with an optional link, edited in Mission
// Control and published with the rest of the site. Its words are a Markdown line (bold and italic only). The bar
// can be switched off and keep its words, so a seasonal line comes back next year without retyping; the store
// leaves a hidden bar out (store backend internal/site/pgsource.go).

// maxAnnouncement is the longest line, in letters a shopper reads.
const maxAnnouncement = 100

// Announcement is the bar as the editor shows it and saves it. On is false while it is switched off.
type Announcement struct {
	Text string `json:"text"`
	Href string `json:"href"`
	On   bool   `json:"on"`
}

// checkAnnouncement validates the bar a person typed and returns it as the payload stores it: nil when there is
// nothing written, else the line with its link and whether it is hidden.
func checkAnnouncement(in Announcement) (any, map[string]string) {
	bad := map[string]string{}
	text, ok := catalog.CleanText(in.Text, false)
	href := strings.TrimSpace(in.Href)
	switch {
	case !ok:
		bad["announcement.text"] = "Remove the special characters."
	case text == "" && (in.On || href != ""):
		bad["announcement.text"] = "Write the line for the bar, or switch the bar off."
	default:
		if msg := markdownField(text, mdLine, "announcement", maxAnnouncement); msg != "" {
			bad["announcement.text"] = msg
		}
	}
	if href != "" && !validLink(href) {
		bad["announcement.href"] = "Use a page on this store like /products/classic-leather-belt, or an address starting with https://."
	}
	if len(bad) > 0 || text == "" {
		return nil, bad
	}
	out := map[string]any{"text": text, "hidden": !in.On}
	if href != "" {
		out["href"] = href
	}
	return out, bad
}

// announcementOf reads the bar of a payload as the editor shows it. A bar saved without the switch is on, as
// the store shows it.
func announcementOf(payload map[string]any) Announcement {
	a, _ := payload["announcement"].(map[string]any)
	if a == nil {
		return Announcement{}
	}
	hidden, _ := a["hidden"].(bool)
	return Announcement{Text: str(a["text"]), Href: str(a["href"]), On: !hidden}
}

// announcementFlat adds the bar as readable fields for the history and the diff.
func announcementFlat(a Announcement, out map[string]any) {
	out["announcement_text"], out["announcement_href"] = a.Text, a.Href
	switch {
	case a.Text == "":
		out["announcement_shown"] = ""
	case a.On:
		out["announcement_shown"] = "Shown"
	default:
		out["announcement_shown"] = "Hidden"
	}
}

// announcementReadiness holds back publishing while a bar that is on links to a store page that is not on the
// store.
func announcementReadiness(ctx context.Context, q *dbq.Queries, a Announcement) ([]Item, error) {
	if !a.On || a.Text == "" || a.Href == "" {
		return nil, nil
	}
	live, err := storePageLive(ctx, q, a.Href)
	if err != nil || live {
		return nil, err
	}
	return []Item{{"ANNOUNCEMENT_LINK_MISSING", fmt.Sprintf("The announcement bar leads to %s, which is not on the store. Change the page, remove the link or switch the bar off.", a.Href), "announcement", levelRequired}}, nil
}

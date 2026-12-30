package site

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The footer (S6f): a note line, social links and columns of links, edited in Mission Control and published
// with the rest of the site. A link to a store page can be switched off until that page is on the store; a
// link that is on must lead to a page that exists today, so the footer never leads to a missing page.

// Limits of the footer. To change one, change its line.
const (
	maxFooterNote  = 300
	maxColumns     = 5
	maxColumnLinks = 10
	maxColumnTitle = 30
	maxLinkLabel   = 40
	maxSocial      = 8
)

// network is a place NORAVE has a profile, with the sites its link may point to.
type network struct {
	label string
	hosts []string
}

// networks are the social links the footer takes. A link must point to the network's own site.
var networks = map[string]network{
	"instagram": {"Instagram", []string{"instagram.com"}},
	"amazon":    {"Amazon", []string{"amazon.in", "amazon.com"}},
	"facebook":  {"Facebook", []string{"facebook.com"}},
	"youtube":   {"YouTube", []string{"youtube.com", "youtu.be"}},
	"whatsapp":  {"WhatsApp", []string{"wa.me", "whatsapp.com"}},
	"pinterest": {"Pinterest", []string{"pinterest.com", "pin.it"}},
	"x":         {"X", []string{"x.com", "twitter.com"}},
}

// FooterLink is one link of a column. On is false while its page is not on the store yet.
type FooterLink struct {
	Label string `json:"label"`
	Href  string `json:"href"`
	On    bool   `json:"on"`
}

// FooterColumn is a heading with its links.
type FooterColumn struct {
	Title string       `json:"title"`
	Links []FooterLink `json:"links"`
}

// FooterSocial is one social profile.
type FooterSocial struct {
	Network string `json:"network"`
	Href    string `json:"href"`
}

// Footer is the footer as the editor shows it and saves it.
type Footer struct {
	Note    string         `json:"note"`
	Social  []FooterSocial `json:"social"`
	Columns []FooterColumn `json:"columns"`
}

func onHost(host string, allowed []string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, h := range allowed {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

func cleanLine(raw string, max int, field, what string, bad map[string]string) string {
	v, ok := catalog.CleanText(raw, false)
	switch {
	case !ok:
		bad[field] = "Remove the special characters."
	case utf8.RuneCountInString(v) > max:
		bad[field] = fmt.Sprintf("Keep the %s to %d characters or fewer.", what, max)
	}
	return v
}

func checkSocial(in []FooterSocial, bad map[string]string) []any {
	if len(in) > maxSocial {
		bad["footer.social"] = fmt.Sprintf("Keep to %d social links.", maxSocial)
	}
	out := []any{}
	seen := map[string]bool{}
	for i, s := range in {
		field := fmt.Sprintf("footer.social.%d", i)
		n, known := networks[s.Network]
		href := strings.TrimSpace(s.Href)
		u, err := url.Parse(href)
		switch {
		case !known:
			bad[field] = "Choose where this link goes."
		case seen[s.Network]:
			bad[field] = fmt.Sprintf("%s is in the list twice.", n.label)
		case !validLink(href) || err != nil || u.Scheme != "https" || !onHost(u.Host, n.hosts):
			bad[field] = fmt.Sprintf("Paste the https address of the %s page, for example https://%s/norave.india.", n.label, n.hosts[0])
		default:
			out = append(out, map[string]any{"network": s.Network, "label": n.label, "href": href})
		}
		seen[s.Network] = true
	}
	return out
}

func checkColumns(in []FooterColumn, bad map[string]string) []any {
	if len(in) > maxColumns {
		bad["footer.columns"] = fmt.Sprintf("Keep to %d columns.", maxColumns)
	}
	out := []any{}
	for c, col := range in {
		cf := fmt.Sprintf("footer.columns.%d", c)
		title := cleanLine(col.Title, maxColumnTitle, cf+".title", "heading", bad)
		if title == "" {
			bad[cf+".title"] = "Give the column a heading."
		}
		if len(col.Links) > maxColumnLinks {
			bad[cf+".links"] = fmt.Sprintf("Keep to %d links in a column.", maxColumnLinks)
		}
		links := []any{}
		for l, ln := range col.Links {
			lf := fmt.Sprintf("%s.links.%d", cf, l)
			label := cleanLine(ln.Label, maxLinkLabel, lf+".label", "link text", bad)
			href := strings.TrimSpace(ln.Href)
			if label == "" {
				bad[lf+".label"] = "Give the link its text."
			}
			if !validLink(href) {
				bad[lf+".href"] = "Use a page on this store like /products/classic-leather-belt or an https address."
			}
			links = append(links, map[string]any{"label": label, "href": href, "hidden": !ln.On})
		}
		out = append(out, map[string]any{"title": title, "links": links})
	}
	return out
}

// checkFooter validates the footer a person typed and returns it as the payload stores it.
func checkFooter(in Footer) (map[string]any, map[string]string) {
	bad := map[string]string{}
	note, ok := catalog.CleanText(in.Note, true)
	switch {
	case !ok:
		bad["footer.note"] = "Remove the special characters."
	default:
		if msg := markdownField(note, mdText, "note", maxFooterNote); msg != "" {
			bad["footer.note"] = msg
		}
	}
	social := checkSocial(in.Social, bad)
	columns := checkColumns(in.Columns, bad)
	return map[string]any{"note": note, "social": social, "columns": columns}, bad
}

// footerOf reads the footer of a payload as the editor shows it.
func footerOf(payload map[string]any) Footer {
	out := Footer{Social: []FooterSocial{}, Columns: []FooterColumn{}}
	f, _ := payload["footer"].(map[string]any)
	if f == nil {
		return out
	}
	out.Note = str(f["note"])
	social, _ := f["social"].([]any)
	for _, raw := range social {
		if m, ok := raw.(map[string]any); ok {
			out.Social = append(out.Social, FooterSocial{Network: str(m["network"]), Href: str(m["href"])})
		}
	}
	columns, _ := f["columns"].([]any)
	for _, raw := range columns {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		col := FooterColumn{Title: str(m["title"]), Links: []FooterLink{}}
		links, _ := m["links"].([]any)
		for _, rl := range links {
			if l, ok := rl.(map[string]any); ok {
				hidden, _ := l["hidden"].(bool)
				col.Links = append(col.Links, FooterLink{Label: str(l["label"]), Href: str(l["href"]), On: !hidden})
			}
		}
		out.Columns = append(out.Columns, col)
	}
	return out
}

// footerFlat adds the footer as three readable fields for the history and the diff.
func footerFlat(f Footer, out map[string]any) {
	out["footer_note"] = f.Note
	social := make([]string, 0, len(f.Social))
	for _, s := range f.Social {
		social = append(social, networks[s.Network].label+": "+s.Href)
	}
	out["footer_social"] = strings.Join(social, "\n")
	cols := make([]string, 0, len(f.Columns))
	for _, c := range f.Columns {
		links := make([]string, 0, len(c.Links))
		for _, l := range c.Links {
			state := ""
			if !l.On {
				state = " (off)"
			}
			links = append(links, fmt.Sprintf("%s %s%s", l.Label, l.Href, state))
		}
		cols = append(cols, c.Title+": "+strings.Join(links, ", "))
	}
	out["footer_columns"] = strings.Join(cols, "\n")
}

// pages says which store pages exist for the document being checked: the ones live in the database, and the
// contact page when the document itself fills it in (it is published together with the link to it).
type pages struct {
	q       *dbq.Queries
	contact bool            // the contact page has something to show
	slugs   map[string]bool // content pages (/pages/<slug>) that are on the store: present and not hidden
	journal bool            // /journal has a story to show
	// women says whether the women's side is there for whoever follows the link, and womenJournal whether it has a story.
	women, womenJournal bool
	// product says whether a product is on the store. Left nil, the database answers.
	product func(ctx context.Context, slug string) (bool, error)
	// collection says whether a category is on the store, and anyCollection whether there is any. Left nil, the
	// database answers.
	collection    func(ctx context.Context, slug string) (bool, error)
	anyCollection func(ctx context.Context) (bool, error)
}

// live says whether a link leads to a page that exists today: an https address (its shape is checked already),
// the home page, the contact page when it has details, the Journal when a story is on the store, a content page that is not hidden, a product on the
// store, the categories page when at least one category is on the store, a category on the store, or search
// (always there, with or without a query), the shop or Track your order (always there). Other store pages arrive with later steps and are added here then.
func (p pages) live(ctx context.Context, href string) (bool, error) {
	if !strings.HasPrefix(href, "/") {
		return true, nil
	}
	path, _, _ := strings.Cut(href, "#")
	if i := strings.Index(path, "?"); i >= 0 {
		path = path[:i]
	}
	path = strings.TrimSuffix(path, "/")
	slug, isProduct := strings.CutPrefix(path, "/products/")
	pageSlug, isPage := strings.CutPrefix(path, "/pages/")
	colSlug, isCollection := strings.CutPrefix(path, "/collections/")
	switch {
	case path == "", path == "/search", path == "/shop", path == "/track", path == "/lookbook":
		// Always there: search with or without a query, the shop with every live piece (or none yet), Track your order.
		// The Lookbook too: the store leaves its link out of the menu and footer while it has no look.
		return true, nil
	case path == "/collections":
		if p.anyCollection != nil {
			return p.anyCollection(ctx)
		}
		return p.q.AnyCollectionOnStore(ctx)
	case isCollection && colSlug != "" && !strings.Contains(colSlug, "/"):
		if p.collection != nil {
			return p.collection(ctx, colSlug)
		}
		return p.q.CollectionOnStore(ctx, colSlug)
	case path == "/contact":
		return p.contact, nil
	case path == "/journal":
		return p.journal, nil
	case path == "/women", path == "/women/shop", path == "/women/lookbook":
		return p.women, nil
	case path == "/women/journal":
		return p.women && p.womenJournal, nil
	case isPage && !strings.Contains(pageSlug, "/"):
		return p.slugs[pageSlug], nil
	case isProduct && slug != "" && !strings.Contains(slug, "/"):
		if p.product != nil {
			return p.product(ctx, slug)
		}
		return p.q.ProductOnStore(ctx, slug)
	}
	return false, nil
}

// textLinkReadiness lists the links inside a Markdown text (the home body, the footer note) that lead to a store
// page that is not on the store.
func textLinkReadiness(ctx context.Context, p pages, src, where, section string) ([]Item, error) {
	out := []Item{}
	for _, l := range markdownLinks(src) {
		live, err := p.live(ctx, l.Href)
		if err != nil {
			return nil, err
		}
		if !live {
			out = append(out, Item{"TEXT_LINK_MISSING", fmt.Sprintf("The link %q in %s leads to %s, which is not on the store. Change the page or remove the link.", l.Label, where, l.Href), section, levelRequired})
		}
	}
	return out, nil
}

// footerReadiness lists the footer links that are on but lead to a page that is not on the store, so they are
// switched off or fixed before publishing.
func footerReadiness(ctx context.Context, p pages, f Footer) ([]Item, error) {
	out := []Item{}
	for _, c := range f.Columns {
		for _, l := range c.Links {
			if !l.On {
				continue
			}
			live, err := p.live(ctx, l.Href)
			if err != nil {
				return nil, err
			}
			if !live {
				out = append(out, Item{"FOOTER_LINK_MISSING", fmt.Sprintf("The footer link %q leads to %s, which is not on the store. Switch it off or change the page.", l.Label, l.Href), "footer", levelRequired})
			}
		}
	}
	return out, nil
}

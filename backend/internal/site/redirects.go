package site

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// Redirects (S6f): an old store address sends shoppers and search engines on to a new one, so a renamed product
// or a removed page never leaves a dead link in search results or shared messages. Edited in Mission Control and
// published with the rest of the site; the store answers an old address with a permanent redirect.

// maxRedirects is the most redirects the site keeps.
const maxRedirects = 100

// Redirect is one old address and where it now leads.
type Redirect struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// redirectPath is the old address as the store matches it: a path on this store with no query or fragment, and
// without a trailing slash. ok is false for anything else.
func redirectPath(raw string) (string, bool) {
	v := strings.TrimSpace(raw)
	if v == "" || !strings.HasPrefix(v, "/") || strings.HasPrefix(v, "//") || strings.ContainsAny(v, " \\\t\r\n?#") || len(v) > maxLinkLength {
		return "", false
	}
	if _, err := url.Parse(v); err != nil {
		return "", false
	}
	if len(v) > 1 {
		v = strings.TrimRight(v, "/")
	}
	return v, v != "/"
}

// checkRedirects validates the redirects a person typed and returns them as the payload stores them. Each old
// address appears once, never leads to itself, and never leads to another old address, so no shopper is bounced
// twice or in a circle.
func checkRedirects(in []Redirect) ([]any, map[string]string) {
	bad := map[string]string{}
	if len(in) > maxRedirects {
		bad["redirects"] = fmt.Sprintf("Keep to %d redirects.", maxRedirects)
	}
	froms := map[string]int{}
	clean := make([]Redirect, len(in))
	for i, r := range in {
		f := fmt.Sprintf("redirects.%d", i)
		from, ok := redirectPath(r.From)
		switch {
		case !ok:
			bad[f+".from"] = "Use an old address on this store like /products/old-belt. The home page cannot be redirected."
		case froms[from] > 0:
			bad[f+".from"] = "This old address is in the list twice."
		default:
			froms[from] = i + 1
		}
		to := strings.TrimSpace(r.To)
		if !validLink(to) {
			bad[f+".to"] = "Use a page on this store like /products/classic-leather-belt or an https address."
		}
		clean[i] = Redirect{From: from, To: to}
	}
	out := make([]any, 0, len(clean))
	for i, r := range clean {
		f := fmt.Sprintf("redirects.%d.to", i)
		if bad[f] == "" && strings.HasPrefix(r.To, "/") {
			target, _ := redirectPath(r.To)
			switch {
			case target == r.From:
				bad[f] = "An address cannot lead to itself."
			case froms[target] > 0:
				bad[f] = fmt.Sprintf("%s is itself redirected. Send this one straight to where that one leads.", target)
			}
		}
		out = append(out, map[string]any{"from": r.From, "to": r.To})
	}
	return out, bad
}

// redirectsOf reads the redirects of a payload.
func redirectsOf(payload map[string]any) []Redirect {
	out := []Redirect{}
	list, _ := payload["redirects"].([]any)
	for _, raw := range list {
		if m, ok := raw.(map[string]any); ok {
			out = append(out, Redirect{From: str(m["from"]), To: str(m["to"])})
		}
	}
	return out
}

// redirectsFlat adds the redirects as one readable field for the history and the diff.
func redirectsFlat(rs []Redirect, out map[string]any) {
	lines := make([]string, 0, len(rs))
	for _, r := range rs {
		lines = append(lines, r.From+" to "+r.To)
	}
	out["redirects"] = strings.Join(lines, "\n")
}

// redirectsReadiness holds back publishing while a redirect leads to a store page that is not on the store, so a
// fix for one dead link never makes another.
func redirectsReadiness(ctx context.Context, p pages, rs []Redirect) ([]Item, error) {
	out := []Item{}
	for _, r := range rs {
		if !strings.HasPrefix(r.To, "/") {
			continue
		}
		live, err := p.live(ctx, r.To)
		if err != nil {
			return nil, err
		}
		if !live {
			out = append(out, Item{"REDIRECT_LINK_MISSING", fmt.Sprintf("%s leads to %s, which is not on the store. Change where it leads or remove it.", r.From, r.To), "redirects", levelRequired})
		}
	}
	return out, nil
}

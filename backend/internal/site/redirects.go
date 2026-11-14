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

// redirectPath is the old address as the store matches it: a path on this store in lower case, with repeated
// slashes made one and no trailing slash, and no query or fragment. ok is false for anything else.
func redirectPath(raw string) (string, bool) {
	v := strings.TrimSpace(raw)
	if v == "" || !strings.HasPrefix(v, "/") || strings.HasPrefix(v, "//") || strings.ContainsAny(v, " \\\t\r\n?#") || len(v) > maxLinkLength {
		return "", false
	}
	if _, err := url.Parse(v); err != nil {
		return "", false
	}
	v = strings.ToLower(v)
	for strings.Contains(v, "//") {
		v = strings.ReplaceAll(v, "//", "/")
	}
	if len(v) > 1 {
		v = strings.TrimRight(v, "/")
	}
	return v, v != "/"
}

// targetPath is the store path a redirect leads to, without its query or fragment, matched like an old address.
func targetPath(to string) (string, bool) {
	if i := strings.IndexAny(to, "?#"); i >= 0 {
		to = to[:i]
	}
	return redirectPath(to)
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
	clean := make([]Redirect, 0, len(in))
	for i, r := range in {
		// A row left empty is not a redirect: it is dropped instead of blocking the save.
		if strings.TrimSpace(r.From) == "" && strings.TrimSpace(r.To) == "" {
			clean = append(clean, Redirect{})
			continue
		}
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
		clean = append(clean, Redirect{From: from, To: to})
	}
	out := make([]any, 0, len(clean))
	for i, r := range clean {
		if r == (Redirect{}) {
			continue
		}
		f := fmt.Sprintf("redirects.%d.to", i)
		target, ok := targetPath(r.To)
		if bad[f] == "" && strings.HasPrefix(r.To, "/") && ok {
			switch {
			case r.From != "" && target == r.From:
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
// fix for one dead link never makes another, and while an old address is a page still on the store, which the
// redirect would hide. Each path is looked up once however many redirects share it.
func redirectsReadiness(ctx context.Context, p pages, rs []Redirect) ([]Item, error) {
	out := []Item{}
	seen := map[string]bool{}
	live := func(path string) (bool, error) {
		if v, ok := seen[path]; ok {
			return v, nil
		}
		v, err := p.live(ctx, path)
		seen[path] = v
		return v, err
	}
	for _, r := range rs {
		hidden, err := live(r.From)
		if err != nil {
			return nil, err
		}
		if hidden {
			out = append(out, Item{"REDIRECT_HIDES_PAGE", fmt.Sprintf("%s is still on the store, so redirecting it would hide that page. Remove the redirect or take the page down first.", r.From), "redirects", levelRequired})
		}
		if !strings.HasPrefix(r.To, "/") {
			continue
		}
		ok, err := live(r.To)
		if err != nil {
			return nil, err
		}
		if !ok {
			out = append(out, Item{"REDIRECT_LINK_MISSING", fmt.Sprintf("%s leads to %s, which is not on the store. Change where it leads or remove it.", r.From, r.To), "redirects", levelRequired})
		}
	}
	return out, nil
}

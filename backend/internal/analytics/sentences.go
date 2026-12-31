// Package analytics is the read side of counting visits (S7c): Live, the visitors list, one visit's timeline and
// the funnel, and the team device link. The store writes the visits and events; Mission Control only reads them.
package analytics

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// This file turns events into the plain sentences the screens show. No times in them (the screen adds its own),
// and no dashes.

// Names gives product, collection and content page names by their address words, read from the catalogue and the
// published site. A word with no name falls back to the word itself.
type Names struct {
	Products    map[string]string
	Collections map[string]string
	Pages       map[string]string
}

// Event is one thing a shopper did, with its details already decoded.
type Event struct {
	Name  string
	Path  string
	Props map[string]any
}

// Who is how a visit is introduced in the live feed.
type Who struct {
	City      string
	Source    string
	Campaign  string
	Returning bool
}

// decodeProps reads the details of an event; anything that is not an object is no details.
func decodeProps(raw []byte) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	return m
}

// SourceLabel says where a visit came from in plain words.
func SourceLabel(source, campaign string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "instagram", "ig":
		return "Instagram"
	case "whatsapp":
		return "WhatsApp"
	case "google":
		return "Google"
	case "bing":
		return "Bing"
	case "duckduckgo":
		return "DuckDuckGo"
	case "yahoo":
		return "Yahoo"
	case "pinterest":
		return "Pinterest"
	case "other":
		return "another site"
	case "facebook", "fb":
		return "Facebook"
	case "ai":
		return "AI assistants"
	case "", "direct", "(direct)":
		return "a typed address"
	}
	if c := strings.TrimSpace(campaign); c != "" {
		return c
	}
	return strings.TrimSpace(source)
}

// Intro is "A visitor from Jaipur, from Instagram" or "A returning visitor from Jaipur, from a typed address".
func (w Who) Intro() string {
	out := "A visitor"
	if w.Returning {
		out = "A returning visitor"
	}
	if c := strings.TrimSpace(w.City); c != "" {
		out += " from " + c
	}
	return out + ", from " + SourceLabel(w.Source, w.Campaign)
}

// Feed is the sentence of the live feed: who, then what. ok is false for an event the feed does not show.
func (n Names) Feed(w Who, e Event) (string, bool) {
	a, ok := n.action(e)
	if !ok || e.Name == "page_leave" {
		return "", false
	}
	return w.Intro() + ", " + a, true
}

// Timeline is the sentence of one visit's timeline: what happened, starting with a capital.
func (n Names) Timeline(e Event) (string, bool) {
	if e.Name == "page_leave" {
		return n.leave(e), true
	}
	a, ok := n.action(e)
	if !ok {
		return "", false
	}
	return upperFirst(a), true
}

// action is what the shopper did, in lower case, without who: "opened Ranch Belt".
func (n Names) action(e Event) (string, bool) {
	p := e.Props
	switch e.Name {
	case "page_view":
		return "opened " + n.page(e.Path), true
	case "product_view":
		return "opened " + n.product(str(p["slug"])), true
	case "collection_view":
		return "opened the " + n.collection(str(p["slug"])) + " collection", true
	case "shop_view":
		if strings.HasPrefix(e.Path, "/women/") {
			return "opened " + n.page(e.Path), true
		}
		return "opened the shop page", true
	case "tile_open":
		return "opened the " + n.collection(str(p["slug"])) + " collection from the category tiles", true
	case "load_more":
		return "loaded more pieces on " + n.listing(e) + shownText(p), true
	case "search":
		return search(p), true
	case "filter":
		return "filtered " + n.listing(e) + filterBy(p), true
	case "sort":
		return "sorted " + n.listing(e) + " by " + sortBy(str(p["sort"])), true
	case "size_pick":
		size := str(p["size"])
		if size == "" {
			return "picked a size on " + n.product(str(p["slug"])), true
		}
		return "picked size " + size + " on " + n.product(str(p["slug"])), true
	case "saved_piece":
		return "saved " + n.product(str(p["slug"])), true
	case "size_guide_open":
		return "opened the size guide on " + n.product(str(p["slug"])), true
	case "photo_swipe":
		return "looked through the photos of " + n.product(str(p["slug"])), true
	case "look_open":
		return "opened a lookbook look", true
	case "rail_open":
		return "opened " + n.product(str(p["slug"])) + " from the rail", true
	case "recent_open":
		return "opened " + n.product(str(p["slug"])) + " from Recently viewed", true
	case "pair_open":
		return "opened " + n.product(str(p["slug"])) + " from Wear it with", true
	case "link_out":
		if h := str(p["host"]); h != "" {
			return "left for " + clip(h, 80), true
		}
		return "left for another site", true
	case "list_join":
		if str(p["slug"]) == "" {
			return "joined a list", true
		}
		return "joined the " + n.listName(str(p["list"]), str(p["slug"])) + " list", true
	case "signup":
		// A signup section: every new batch, not one piece. The page word is "home" for the home page.
		switch page := str(p["slug"]); page {
		case "", "home":
			return "signed up to hear of every new batch on the home page", true
		default:
			return "signed up to hear of every new batch on /pages/" + clip(page, 80), true
		}
	case "bag_add":
		return "added " + n.bagPiece(p, true) + " to the bag", true
	case "bag_change":
		return "changed " + n.bagPiece(p, false) + " to " + quantity(p) + " in the bag", true
	case "bag_remove":
		return "removed " + n.bagPiece(p, false) + " from the bag", true
	// Checkout (S9a-4c), written by the store's server. checkout_open only counts in the Funnel: the page's own
	// view already says "opened the checkout page", also on a visit the step missed. The order lines tell the payment.
	case "pay_start":
		// The order made with a redeem code carries it (Phase 7), so Live shows a code was used.
		with := ""
		if c := str(p["code"]); c != "" {
			with = " with the code " + clip(c, 24)
		}
		if o := str(p["order"]); o != "" {
			return "started paying for " + clip(o, 40) + with, true
		}
		return "started paying" + with, true
	// Shopper accounts (S8b). The store writes no name or email on these, and none is shown.
	case "account_signed_up":
		return "signed up with Google", true
	case "account_signed_in":
		return "signed in with Google", true
	case "account_signed_out":
		return "signed out", true
	case "account_deleted":
		return "deleted their account", true
	case "account_signed_up_code":
		return "signed up with an email code", true
	case "account_signed_in_code":
		return "signed in with an email code", true
	case "account_signed_in_password":
		return "signed in with a password", true
	case "account_password_set":
		return "set a password", true
	// Return or exchange on a delivered order (5b2); the event carries no order or piece.
	case "return_asked":
		if b, _ := p["exchange"].(bool); b {
			return "asked to exchange a size", true
		}
		return "asked to return a piece", true
	// A review written or changed on a delivered piece (Phase 8a).
	case "review_written":
		stars, _ := p["stars"].(float64)
		if stars < 1 || stars > 5 {
			return "reviewed " + n.product(str(p["slug"])), true
		}
		if stars == 1 {
			return "reviewed " + n.product(str(p["slug"])) + ", 1 star", true
		}
		return fmt.Sprintf("reviewed %s, %d stars", n.product(str(p["slug"])), int(stars)), true
	// The store kept on a Home Screen or in a computer's Dock (HS6).
	case "app_card":
		place := "Home Screen"
		if sys := str(p["system"]); sys == "mac" || sys == "windows" || sys == "other" {
			place = "computer"
		}
		switch str(p["step"]) {
		case "shown":
			return "saw the card to add the store to their " + place, true
		case "steps":
			return "opened the steps to add the store to their " + place, true
		case "dismissed":
			return "closed the card to add the store to their " + place, true
		case "added":
			return "added the store to their " + place, true
		case "first_open":
			return "opened the store as an app for the first time", true
		case "open":
			return "opened the store as an app", true
		}
		return "", false
	// The season (W6): the lights switch shoppers had for its first days, still in old visits, and the moment the store
	// turned to the New Year.
	case "lights":
		if on, _ := p["on"].(bool); on {
			return "switched the festive lights on", true
		}
		return "switched the festive lights off", true
	case "midnight":
		switch str(p["step"]) {
		case "seen":
			return "saw the store turn to the New Year at midnight", true
		case "skipped":
			return "ended the midnight moment early", true
		}
	case "notice":
		switch str(p["choice"]) {
		case "all":
			return "allowed this device to be remembered", true
		case "day":
			return "chose to be counted today only", true
		}
	}
	return "", false
}

// bagPiece names a piece in the bag: "Ranch Belt in size M", with the number first when an add was for more than one.
func (n Names) bagPiece(p map[string]any, counted bool) string {
	piece := n.product(str(p["slug"]))
	if size := str(p["size"]); size != "" {
		piece += " in size " + clip(size, 40)
	}
	if q, ok := p["quantity"].(float64); counted && ok && q > 1 {
		return fmt.Sprintf("%d of %s", int(q), piece)
	}
	return piece
}

// quantity is the number a bag line was changed to, in figures.
func quantity(p map[string]any) string {
	if q, ok := p["quantity"].(float64); ok && q >= 1 {
		return fmt.Sprintf("%d", int(q))
	}
	return "a new amount"
}

func (n Names) product(slug string) string {
	if slug == "" {
		return "a product"
	}
	if name := n.Products[slug]; name != "" {
		return name
	}
	return slug
}

// listName names the product or collection a list belongs to.
func (n Names) listName(kind, slug string) string {
	if kind == "collection" {
		return n.collection(slug)
	}
	return n.product(slug)
}

func (n Names) collection(slug string) string {
	if name := n.Collections[slug]; name != "" {
		return name
	}
	return slug
}

// listing names the list a filter, sort or Load more was on: the shop page (told apart by its address, since it
// shares the collection list), else the collection.
func (n Names) listing(e Event) string {
	switch strings.TrimRight(strings.SplitN(e.Path, "?", 2)[0], "/") {
	case "/shop":
		return "the shop page"
	case "/women/shop":
		return "the women's shop"
	case "/search":
		return "the search results"
	}
	// The new store's search sends its Deals chip as a filter on "search" (store src/v2/search/search-controls.tsx).
	if str(e.Props["slug"]) == "search" {
		return "the search results"
	}
	return n.collectionOrAll(str(e.Props["slug"]))
}

// shownText is ", 48 now showing" for a Load more, or nothing without a count.
func shownText(p map[string]any) string {
	if n, ok := p["shown"].(float64); ok && n > 0 {
		return fmt.Sprintf(", %d now showing", int(n))
	}
	return ""
}

// collectionOrAll names the collection a filter or sort was on, or says so when the page had none.
func (n Names) collectionOrAll(slug string) string {
	if slug == "" {
		return "the products"
	}
	return "the " + n.collection(slug) + " collection"
}

// page names a page by its address: the home page, a product or collection by its name, a content page by its
// title, else the address itself.
func (n Names) page(path string) string {
	path = strings.TrimRight(strings.SplitN(path, "?", 2)[0], "/")
	switch path {
	case "":
		return "the home page"
	case "/collections":
		return "all collections"
	case "/search":
		return "search"
	case "/shop":
		return "the shop page"
	case "/women":
		return "the women's front page"
	case "/women/shop":
		return "the women's shop"
	case "/lookbook":
		return "the men's Lookbook"
	case "/women/lookbook":
		return "the women's Lookbook"
	case "/women/journal":
		return "the women's Journal"
	case "/contact":
		return "the contact page"
	case "/journal":
		return "the Journal"
	case "/sign-in":
		return "the sign in page"
	case "/account":
		return "their account"
	case "/account/welcome":
		return "the welcome after signing up"
	case "/checkout":
		return "the checkout page"
	}
	if slug, ok := strings.CutPrefix(path, "/products/"); ok && !strings.Contains(slug, "/") {
		return n.product(slug)
	}
	if slug, ok := strings.CutPrefix(path, "/collections/"); ok && !strings.Contains(slug, "/") {
		return "the " + n.collection(slug) + " collection"
	}
	if slug, ok := strings.CutPrefix(path, "/pages/"); ok && !strings.Contains(slug, "/") {
		if t := n.Pages[slug]; t != "" {
			return t
		}
	}
	return clip(path, 80)
}

// leave is "Spent 1 min 20 s on Ranch Belt, scrolled 75%".
func (n Names) leave(e Event) string {
	where := n.page(e.Path)
	out := "Left " + where
	if ms, ok := num(e.Props["ms"]); ok && ms >= 1000 {
		out = "Spent " + duration(time.Duration(ms)*time.Millisecond) + " on " + where
	}
	if d, ok := num(e.Props["depth"]); ok && d > 0 {
		if d > 100 {
			d = 100
		}
		out += ", scrolled " + strconv.Itoa(int(d)) + "%"
	}
	return out
}

// duration writes a length of time as "45 s", "1 min 20 s" or "2 min".
func duration(d time.Duration) string {
	s := int(d.Round(time.Second).Seconds())
	if s < 60 {
		return fmt.Sprintf("%d s", s)
	}
	if s%60 == 0 {
		return fmt.Sprintf("%d min", s/60)
	}
	return fmt.Sprintf("%d min %d s", s/60, s%60)
}

// search is "searched “belt”, 3 results". The words typed are the ones the store sent, trimmed.
func search(p map[string]any) string {
	q := clip(strings.TrimSpace(str(p["q"])), 60)
	out := "searched “" + q + "”"
	if r, ok := num(p["results"]); ok {
		switch {
		case r == 1:
			out += ", 1 result"
		case r >= 0:
			out += fmt.Sprintf(", %d results", int(r))
		}
	}
	return out
}

// stateWords are the store's sell states as its filter names them (store collection-filters.tsx STATE_WORDS).
var stateWords = map[string]string{"ready": "ready to ship", "preorder": "pre-order", "notify": "coming soon"}

// maxFilterRupees bounds a price a shopper filtered by, as the store's API does, so an odd number never reads as money.
const maxFilterRupees = 10_00_000

// filterBy is " by size M, colour Black, ₹1,000 to ₹3,000, deals, pre-order, at least 20% off and in stock", or
// nothing when no filter was set. Prices arrive in whole rupees (store collection-browser.tsx), from 17 Dec 2026.
func filterBy(p map[string]any) string {
	var parts []string
	if s := str(p["size"]); s != "" {
		parts = append(parts, "size "+clip(s, 30))
	}
	if c := str(p["colour"]); c != "" {
		parts = append(parts, "colour "+clip(c, 30))
	}
	if pr := priceRange(p["min_price"], p["max_price"]); pr != "" {
		parts = append(parts, pr)
	}
	if truthy(p["offers"]) {
		parts = append(parts, "deals")
	}
	for _, st := range strings.Split(str(p["state"]), ",") {
		if w := stateWords[strings.TrimSpace(st)]; w != "" {
			parts = append(parts, w)
		}
	}
	if d, ok := num(p["discount"]); ok && d >= 1 && d <= 100 {
		parts = append(parts, fmt.Sprintf("at least %d%% off", int(d)))
	}
	if truthy(p["available"]) {
		parts = append(parts, "in stock")
	}
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return " by " + parts[0]
	}
	return " by " + strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

// priceRange is "₹1,000 to ₹3,000", "from ₹1,000" or "up to ₹3,000" for the whole rupee bounds a shopper set, or
// nothing when neither is a sensible price.
func priceRange(lo, hi any) string {
	bound := func(v any) (int64, bool) {
		f, ok := num(v)
		if !ok || f < 0 || f > maxFilterRupees {
			return 0, false
		}
		return int64(f) * 100, true
	}
	l, hasLo := bound(lo)
	h, hasHi := bound(hi)
	hasLo, hasHi = hasLo && l > 0, hasHi && h > 0 // a bound of ₹0 is no bound at all
	switch {
	case hasLo && hasHi:
		return catalog.FormatRupees(l) + " to " + catalog.FormatRupees(h)
	case hasLo:
		return "from " + catalog.FormatRupees(l)
	case hasHi:
		return "up to " + catalog.FormatRupees(h)
	}
	return ""
}

// sortBy words the sort the store sent ("price_asc", "price-desc", "newest").
func sortBy(s string) string {
	l := strings.ToLower(s)
	switch {
	case strings.Contains(l, "price") && (strings.Contains(l, "asc") || strings.Contains(l, "low")):
		return "price, low to high"
	case strings.Contains(l, "price") && (strings.Contains(l, "desc") || strings.Contains(l, "high")):
		return "price, high to low"
	case strings.Contains(l, "price"):
		return "price"
	case l == "":
		return "the default order"
	}
	return clip(strings.NewReplacer("_", " ", "-", " ").Replace(l), 30)
}

// str reads a detail as text; numbers and anything else give "".
func str(v any) string {
	s, _ := v.(string)
	return s
}

// num reads a detail as a number, from a JSON number or a numeric string.
func num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

// truthy reads a detail that means yes: true, "true", "1" or a number above zero.
func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x == "true" || x == "1"
	case float64:
		return x > 0
	}
	return false
}

// clip keeps a text to at most max letters, so a long address never fills a sentence.
func clip(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max]) + "..."
}

func upperFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

// line is one sentence with the visit and moment it belongs to, before repeats are removed.
type line struct {
	At    time.Time
	Visit string
	Text  string
}

// dedupe drops a sentence that repeats the one just before it in the same visit within five seconds, so a page
// view and the product view it comes with read as one step. Lines go in order, newest first or oldest first.
func dedupe(in []line) []line {
	out := make([]line, 0, len(in))
	for _, i := range dedupeIdx(in) {
		out = append(out, in[i])
	}
	return out
}

// dedupeIdx is dedupe, giving the positions of the lines kept.
func dedupeIdx(in []line) []int {
	last := map[string]line{}
	out := make([]int, 0, len(in))
	for i, l := range in {
		if p, ok := last[l.Visit]; ok && p.Text == l.Text {
			d := l.At.Sub(p.At)
			if d < 0 {
				d = -d
			}
			if d <= 5*time.Second {
				continue
			}
		}
		last[l.Visit] = l
		out = append(out, i)
	}
	return out
}

package site

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// The women's side of the store (WOMENS-STORE-PLAN.md, H2): who sees it, whether its colours move, its own menu and
// its own words in search results. The store reads the payload key "women" and treats anything it does not know as off,
// with no switch in its header and /women leading to the front page. Only owners and admins move the state and the
// colours (store.design); a version restore brings back only the menu and the words, so an old version never opens or
// closes her side. Her front page's sections live with the other pages (pages.women).

const (
	womenOff      = "off"
	womenTeam     = "team"
	womenEveryone = "everyone"

	wallMoving = "moving"
	wallStill  = "still"
)

// womenNames and wallNames are the choices as people read them in the history and the diff.
var (
	womenNames = map[string]string{womenOff: "Off", womenTeam: "Team only", womenEveryone: "Open to everyone"}
	wallNames  = map[string]string{wallMoving: "Moving", wallStill: "Still"}
)

const womenRefused = "Only owners and admins open or close the women's side, or stop its colours."

// fewWomensPieces is how many pieces her shop should hold before it opens (WOMENS-STORE-PLAN.md, section 13).
const fewWomensPieces = 6

// Women is the whole part, as the editor shows it, saves it and the payload stores it. An empty title or description
// is the house's own (SEO).
type Women struct {
	State       string       `json:"state"`
	Wall        string       `json:"wall"`
	Nav         []FooterLink `json:"nav"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
}

// WomenWords is what Restore default puts back: her menu and her words in search results.
type WomenWords struct {
	Nav         []FooterLink `json:"nav"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
}

var womenWords = WomenWords{
	Nav: []FooterLink{
		{Label: "Shop", Href: "/women/shop", On: true},
		{Label: "Lookbook", Href: "/women/lookbook", On: true},
		{Label: "Journal", Href: "/women/journal", On: true},
	},
	Title:       "Cowboy boots, hats and belts for women",
	Description: "Western boots, hats, belts and wallets for women, made in small numbered batches and finished by hand.",
}

func defaultWomen() Women {
	return Women{State: womenOff, Wall: wallMoving, Nav: womenWords.Nav, Title: womenWords.Title, Description: womenWords.Description}
}

// checkWomen validates the part and returns it as the payload stores it.
func checkWomen(in Women) (any, map[string]string) {
	nav, navBad := checkNav(in.Nav)
	bad := map[string]string{}
	for k, v := range navBad {
		bad["women."+k] = v
	}
	if _, ok := womenNames[in.State]; !ok {
		bad["women.state"] = "Pick Off, Team only or Everyone."
	}
	if _, ok := wallNames[in.Wall]; !ok {
		bad["women.wall"] = "Pick Moving or Still."
	}
	return map[string]any{
		"state": in.State, "wall": in.Wall, "nav": nav,
		"title":       cleanLine(in.Title, maxSEOTitle, "women.title", "title", bad),
		"description": cleanLine(in.Description, maxSEODescription, "women.description", "description", bad),
	}, bad
}

// womenOf reads the part of a payload. One that was never saved is off with everything ready; a state or a wall this
// build does not know is off and moving, as the store reads them.
func womenOf(payload map[string]any) Women {
	w := defaultWomen()
	raw := map[string]any{}
	if err := json.Unmarshal(mustJSON(payload["women"]), &raw); err != nil || len(raw) == 0 {
		return w
	}
	w.Nav, w.Title, w.Description = navOf(raw), str(raw["title"]), str(raw["description"])
	if s := str(raw["state"]); womenNames[s] != "" {
		w.State = s
	}
	if s := str(raw["wall"]); wallNames[s] != "" {
		w.Wall = s
	}
	return w
}

// womenKeys are the readable fields of the part in the history and the diff. The first two are guarded.
var womenKeys = []string{"women_state", "women_wall", "women_nav", "women_title", "women_description"}

func womenFlat(w Women, out map[string]any) {
	menu := map[string]any{}
	navFlat(w.Nav, menu)
	out["women_state"], out["women_wall"], out["women_nav"] = womenNames[w.State], wallNames[w.Wall], menu["nav"]
	out["women_title"], out["women_description"] = w.Title, w.Description
}

// womenAllowed refuses a save or a publish that moves the state or the colours by someone without store.design. The
// menu and the words are any editor's.
func womenAllowed(actor Actor, base, parts map[string]any) error {
	if _, sent := parts["women"]; !sent || auth.Can(actor.Role, auth.PermStoreDesign) {
		return nil
	}
	next, was := womenOf(parts), womenOf(base)
	if next.State == was.State && next.Wall == was.Wall {
		return nil
	}
	return &httpapi.Problem{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: womenRefused, Fields: map[string]string{"women": womenRefused}}
}

// womenMoved is who sees her side and its colours before and after a publish, for the audit log; nil when neither
// changed.
func womenMoved(before, after map[string]any) (was, now map[string]any) {
	a, b := womenOf(before), womenOf(after)
	if a.State == b.State && a.Wall == b.Wall {
		return nil, nil
	}
	of := func(w Women) map[string]any {
		return map[string]any{"state": womenNames[w.State], "wall": wallNames[w.Wall]}
	}
	return of(a), of(b)
}

// womenReadiness is what her side still needs. Off, nobody sees it, so nothing is asked. pieces is how many pieces on
// the store are for women or everyone.
func womenReadiness(ctx context.Context, p pages, w Women, doc PagesDoc, pieces int) ([]Item, error) {
	if w.State == womenOff {
		return nil, nil
	}
	who := "Everyone sees the women's side."
	if w.State == womenTeam {
		who = "Team devices see the women's side; shoppers do not."
	}
	out := []Item{{"WOMEN_ON", who, "women", levelWarning}}
	if pieces < fewWomensPieces {
		have := fmt.Sprintf("%d pieces are", pieces)
		if pieces == 1 {
			have = "1 piece is"
		}
		out = append(out, Item{"WOMEN_FEW_PIECES", fmt.Sprintf("Only %s on the store for women. %d or more makes a shop worth opening.", have, fewWomensPieces), "women", levelWarning})
	}
	shown := visible(doc.Women.Sections)
	if !hasType(shown, typeHero) {
		out = append(out, Item{"WOMEN_NO_HERO", "Add an Opening section to the women's front page, or switch one on.", "pages", levelRequired})
	}
	p.women = true // her own menu and page may lead to her pages before the shoppers can
	more, err := sectionItems(ctx, p, doc.Women.Sections, "the women's front page")
	if err != nil {
		return nil, err
	}
	menu, err := navReadiness(ctx, p, w.Nav)
	if err != nil {
		return nil, err
	}
	for i := range menu {
		menu[i].Section = "women"
	}
	return append(append(out, more...), menu...), nil
}

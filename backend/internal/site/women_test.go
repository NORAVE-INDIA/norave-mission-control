package site

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// womenPayload is a payload whose women's side has the given state, as a save would store it.
func womenPayload(t *testing.T, state, wall string) map[string]any {
	t.Helper()
	w := defaultWomen()
	w.State, w.Wall = state, wall
	v, bad := checkWomen(w)
	if len(bad) != 0 {
		t.Fatalf("a women's side of %s, %s is refused: %v", state, wall, bad)
	}
	return map[string]any{"women": v}
}

func TestCheckWomen(t *testing.T) {
	long := strings.Repeat("a", 200)
	for _, tt := range []struct {
		name  string
		w     Women
		field string
	}{
		{"defaults", defaultWomen(), ""},
		{"no menu and no words", Women{State: womenTeam, Wall: wallStill}, ""},
		{"unknown state", Women{State: "open", Wall: wallMoving}, "women.state"},
		{"empty state", Women{Wall: wallMoving}, "women.state"},
		{"unknown wall", Women{State: womenOff, Wall: "fast"}, "women.wall"},
		{"menu link off the store", Women{State: womenOff, Wall: wallMoving, Nav: []FooterLink{{Label: "Shop", Href: "javascript:alert(1)", On: true}}}, "women.nav.0.href"},
		{"long title", Women{State: womenOff, Wall: wallMoving, Title: long}, "women.title"},
		{"long description", Women{State: womenOff, Wall: wallMoving, Description: long}, "women.description"},
	} {
		_, bad := checkWomen(tt.w)
		if (tt.field == "" && len(bad) != 0) || (tt.field != "" && bad[tt.field] == "") {
			t.Errorf("%s: refusals %v, want %q", tt.name, bad, tt.field)
		}
	}
}

func TestWomenOf(t *testing.T) {
	// A site from before her side, or one this build cannot read, is closed.
	for _, p := range []map[string]any{{}, {"women": nil}, {"women": "yes"}, {"women": map[string]any{"state": "open", "wall": 3}}} {
		if w := womenOf(p); w.State != womenOff || w.Wall != wallMoving {
			t.Errorf("womenOf(%v) = %+v, want off and moving", p, w)
		}
	}
	w := womenOf(womenPayload(t, womenEveryone, wallStill))
	if w.State != womenEveryone || w.Wall != wallStill || len(w.Nav) != 3 || !w.Nav[0].On || w.Title == "" {
		t.Errorf("a saved women's side reads back as %+v", w)
	}
	// A menu emptied on purpose stays empty; the store then shows none.
	v, _ := checkWomen(Women{State: womenOff, Wall: wallMoving})
	if w := womenOf(map[string]any{"women": v}); len(w.Nav) != 0 {
		t.Errorf("an emptied menu came back: %+v", w.Nav)
	}
}

// Until her side is open to everyone the store has one Journal, which shows her stories too.
func TestJournalOfHerStoriesOnly(t *testing.T) {
	doc := pagesMap(PagesDoc{List: []Page{storyPage(&Story{On: true, Side: catalog.SideWomen})}})
	for state, want := range map[string]bool{womenOff: true, womenTeam: true, womenEveryone: false} {
		payload := womenPayload(t, state, wallMoving)
		payload["pages"] = doc
		live, err := pagesFor(nil, payload).live(t.Context(), "/journal")
		if err != nil || live != want {
			t.Errorf("%s: live %v %v, want %v", state, live, err, want)
		}
		if _, offered := hrefs(linkTargets(payload, nil, nil, noThumb))["/journal"]; offered != want {
			t.Errorf("%s: offered %v, want %v", state, offered, want)
		}
	}
}

func TestWomenAllowed(t *testing.T) {
	base := womenPayload(t, womenTeam, wallMoving)
	words := womenOf(base)
	words.Title = "Boots for women"
	same, _ := checkWomen(words)
	for _, tt := range []struct {
		name, role string
		parts      map[string]any
		ok         bool
	}{
		{"owner opens it", "owner", womenPayload(t, womenEveryone, wallMoving), true},
		{"admin closes it", "admin", womenPayload(t, womenOff, wallMoving), true},
		{"editor opens it", "editor", womenPayload(t, womenEveryone, wallMoving), false},
		{"editor stops the colours", "editor", womenPayload(t, womenTeam, wallStill), false},
		{"editor changes the words", "editor", map[string]any{"women": same}, true},
		{"editor leaves it out", "editor", map[string]any{"nav": []any{}}, true},
		{"viewer closes it", "viewer", womenPayload(t, womenOff, wallMoving), false},
	} {
		err := womenAllowed(Actor{Role: tt.role}, base, tt.parts)
		var p *httpapi.Problem
		if (err == nil) != tt.ok || (err != nil && (!errors.As(err, &p) || p.Status != http.StatusForbidden || p.Fields["women"] == "")) {
			t.Errorf("%s: %v, want allowed %v", tt.name, err, tt.ok)
		}
	}
}

func TestRestoreKeepsWhoSeesHerSide(t *testing.T) {
	old := womenPayload(t, womenEveryone, wallStill)
	old["women"].(map[string]any)["title"] = "Old title"
	got := womenOf(restoredPayload(womenPayload(t, womenOff, wallMoving), nil, old))
	if got.State != womenOff || got.Wall != wallMoving || got.Title != "Old title" {
		t.Errorf("after a restore: %+v", got)
	}
}

func TestRestoreKeepsHerFrontPage(t *testing.T) {
	today := emptyPages()
	today.Women.Sections = []Section{{ID: "a", Type: typeHero}}
	base := map[string]any{"pages": pagesMap(today)}
	before := pagesMap(emptyPages())
	delete(before, "women")
	if got := pagesOf(restoredPayload(base, nil, map[string]any{"pages": before})); len(got.Women.Sections) != 1 {
		t.Errorf("a version from before her side took her front page away: %+v", got.Women)
	}
	if _, touched := before["women"]; touched {
		t.Error("the old version itself was changed")
	}
	if got := pagesOf(restoredPayload(base, nil, map[string]any{"pages": pagesMap(emptyPages())})); len(got.Women.Sections) != 0 {
		t.Errorf("a version with her page empty kept today's: %+v", got.Women)
	}
}

func TestWomenInTheHistory(t *testing.T) {
	keys := publish.FieldKeys(publish.SiteFields)
	for _, k := range append([]string{"pages_women"}, womenKeys...) {
		if !contains(keys, k) {
			t.Errorf("SiteFields misses %s", k)
		}
	}
	a, b := map[string]any{}, map[string]any{}
	womenFlat(womenOf(womenPayload(t, womenOff, wallMoving)), a)
	womenFlat(womenOf(womenPayload(t, womenEveryone, wallMoving)), b)
	if got := changedFields(a, b); len(got) != 1 || got[0] != "women_state" {
		t.Errorf("opening her side changed %v", got)
	}
	was, now := womenMoved(womenPayload(t, womenOff, wallMoving), womenPayload(t, womenEveryone, wallMoving))
	if was["state"] != "Off" || now["state"] != "Open to everyone" {
		t.Errorf("audit says %v to %v", was, now)
	}
	if was, _ := womenMoved(a, a); was != nil {
		t.Error("nothing moved, but the audit says it did")
	}
}

func section(typ string) Section { return Section{ID: typ + "_1", Type: typ} }

func TestWomenReadiness(t *testing.T) {
	codes := func(w Women, doc PagesDoc, pieces int) map[string]string {
		items, err := womenReadiness(context.Background(), pages{}, w, doc, pieces)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, it := range items {
			out[it.Code] = it.Level
		}
		return out
	}
	w := defaultWomen()
	if got := codes(w, emptyPages(), 0); len(got) != 0 {
		t.Errorf("closed, it still asks for %v", got)
	}
	w.State = womenTeam
	got := codes(w, emptyPages(), 2)
	if got["WOMEN_NO_HERO"] != levelRequired || got["WOMEN_FEW_PIECES"] != levelWarning || got["NAV_LINK_MISSING"] != levelRequired {
		t.Errorf("an empty side for the team: %v", got) // the Journal link leads nowhere without a story
	}
	doc := emptyPages()
	hero := section(typeHero)
	hero.Headline, hero.CTA = "The West in a New Light", &CTA{Label: "Shop women", Href: "/women/shop"}
	doc.Women.Sections = []Section{hero}
	w.Nav = w.Nav[:2]
	if got := codes(w, doc, 6); len(got) != 1 || got["WOMEN_ON"] != levelWarning {
		t.Errorf("a finished side: %v, want only the reminder that it is on", got)
	}
}

// The door is only on the men's front page, the Journal section only on hers, and no Featured block on her side.
func TestSectionsOfEachFrontPage(t *testing.T) {
	doc := emptyPages()
	doc.Home.Sections = []Section{section(typeDoor), section(typeJournal)}
	doc.Women.Sections = []Section{section(typeJournal), section(typeDoor), section(typeFeatured)}
	doc.List = []Page{{ID: "page_1", Slug: "about", Title: "About", Sections: []Section{section(typeDoor)}}}
	_, bad := checkPages(doc)
	for _, f := range []string{"pages.home.sections.1.type", "pages.women.sections.1.type", "pages.women.sections.2.type", "pages.list.0.sections.0.type"} {
		if bad[f] == "" {
			t.Errorf("%s is not refused: %v", f, bad)
		}
	}
	if len(bad) != 4 {
		t.Errorf("refusals %v, want 4", bad)
	}
}

func TestDoorWaitsForHerSide(t *testing.T) {
	door := section(typeDoor)
	door.Heading = "Women"
	for _, tt := range []struct {
		open bool
		want int
	}{{false, 1}, {true, 0}} {
		items, err := sectionItems(context.Background(), pages{women: tt.open}, []Section{door}, "the home page")
		if err != nil || len(items) != tt.want {
			t.Errorf("her side open %v: %v, %v", tt.open, items, err)
		}
	}
}

func TestStoriesBySide(t *testing.T) {
	story := func(side string) PagesDoc {
		bad := map[string]string{}
		s := checkStory(&Story{On: true, Side: side}, "p", bad)
		if len(bad) != 0 {
			t.Fatalf("side %q refused: %v", side, bad)
		}
		return PagesDoc{List: []Page{{Slug: "suede", Story: s}}}
	}
	for _, tt := range []struct {
		side       string
		men, women bool
	}{{"", true, true}, {"both", true, true}, {"men", true, false}, {"women", false, true}} {
		doc := story(tt.side)
		if hasStories(doc, "men") != tt.men || hasStories(doc, "women") != tt.women {
			t.Errorf("a story for %q is in the wrong Journal", tt.side)
		}
	}
	bad := map[string]string{}
	checkStory(&Story{On: true, Side: "kids"}, "p", bad)
	if bad["p.side"] == "" {
		t.Error("an unknown side is taken")
	}
}

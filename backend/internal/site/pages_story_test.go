package site

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func storyPage(s *Story) Page {
	pg := page("p_aaaa", "hat-size", Section{ID: "s_aaaa", Type: typeText, Body: "Measure above the ears."})
	pg.Story = s
	return pg
}

func TestCheckStory(t *testing.T) {
	today := time.Now().In(ist).Format(time.DateOnly)
	cover := Section{AssetID: goodID, Alt: "A felt hat on a chair"}
	tests := []struct {
		name string
		in   Story
		bad  string
	}{
		{"fine", Story{On: true, Date: today, Excerpt: "How to measure.", Cover: cover}, ""},
		{"no date yet", Story{On: true, Cover: cover}, ""},
		{"nothing but the switch", Story{On: true}, ""},
		{"not a day", Story{On: true, Date: "12 Jan 2027"}, "date"},
		{"a day that does not exist", Story{On: true, Date: "2026-02-30"}, "date"},
		{"a day to come", Story{On: true, Date: "2999-01-01"}, "date"},
		{"excerpt at the limit", Story{On: true, Excerpt: strings.Repeat("é", maxExcerpt)}, ""},
		{"excerpt too long", Story{On: true, Excerpt: strings.Repeat("é", maxExcerpt+1)}, "excerpt"},
		{"a cover that is not from the library", Story{On: true, Cover: Section{AssetID: "x"}}, "cover.asset_id"},
		{"a focus point outside", Story{On: true, Cover: Section{Focus: &Focus{X: 101}}}, "cover.focus"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, bad := checkPages(PagesDoc{List: []Page{storyPage(&tc.in)}})
			if tc.bad == "" && len(bad) != 0 {
				t.Fatalf("refused: %v", bad)
			}
			if tc.bad != "" && (len(bad) != 1 || bad["pages.list.0.story."+tc.bad] == "") {
				t.Fatalf("want %s refused, got %v", tc.bad, bad)
			}
		})
	}
}

// A page that never was a story stores nothing new, and switching a story off keeps its words for next time.
func TestStoryKeptOnlyWhenThereIsOne(t *testing.T) {
	for _, s := range []*Story{nil, {}, {Cover: Section{Focus: &Focus{X: 50, Y: 50}}}} {
		out, _ := checkPages(PagesDoc{List: []Page{storyPage(s)}})
		if got := pagesOf(map[string]any{"pages": out}).List[0].Story; got != nil {
			t.Errorf("stored %+v", got)
		}
	}
	out, _ := checkPages(PagesDoc{List: []Page{storyPage(&Story{Excerpt: "How to measure.", Cover: Section{AssetID: goodID}})}})
	got := pagesOf(map[string]any{"pages": out}).List[0].Story
	if got == nil || got.On || got.Excerpt != "How to measure." || got.Cover.AssetID != goodID || got.Cover.Type != typePhoto {
		t.Errorf("switched off story: %+v", got)
	}
}

func TestStoryCoverIsAPhotographOfThePage(t *testing.T) {
	doc := PagesDoc{List: []Page{storyPage(&Story{On: true, Cover: Section{ID: coverID, Type: typePhoto, AssetID: goodID}})}}
	list := photos(&doc)
	if len(list) != 1 || list[0].path != "pages.list.0.story.cover" || list[0].scope != "p_aaaa" {
		t.Fatalf("photos %+v", list)
	}
	rows := map[string]dbq.ListImageAssetsRow{goodID: {ID: goodID, Status: "ready", Variants: []byte(`[{"ratio":"orig","width":1920,"height":1080,"key":"m/a/1920.webp","bytes":1}]`)}}
	if err := applyImages(list, rows, "https://media.example"); err != nil || doc.List[0].Story.Cover.Image != "https://media.example/m/a/1920.webp" {
		t.Errorf("cover %+v %v", doc.List[0].Story.Cover, err)
	}
	if skipped := dropGone(photos(&doc), nil); len(skipped) != 1 || doc.List[0].Story.Cover.AssetID != "" {
		t.Errorf("a cover that is gone: %+v", skipped)
	}
}

// The first publish dates a story; a date already there, a hidden page and a story switched off are left alone.
func TestDateStories(t *testing.T) {
	hidden := storyPage(&Story{On: true})
	hidden.Hidden = true
	doc := PagesDoc{List: []Page{storyPage(&Story{On: true}), storyPage(&Story{On: true, Date: "2026-12-01"}), hidden, storyPage(&Story{}), storyPage(nil)}}
	// 11 PM on the 11th in London is already the 12th for the store.
	dateStories(&doc, time.Date(2027, 1, 11, 23, 0, 0, 0, time.UTC))
	for i, want := range []string{"2027-01-12", "2026-12-01", "", ""} {
		if got := doc.List[i].Story.Date; got != want {
			t.Errorf("page %d dated %q, want %q", i, got, want)
		}
	}
}

func TestStoryReadiness(t *testing.T) {
	check := func(pg Page) []string {
		items, err := pagesReadiness(t.Context(), fakePages(), PagesDoc{List: []Page{pg}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return codesOf(items)
	}
	if got := check(storyPage(&Story{On: true})); !slices.Contains(got, "STORY_COVER_MISSING") {
		t.Errorf("no cover: %v", got)
	}
	if got := check(storyPage(&Story{On: true, Cover: Section{AssetID: goodID}})); !slices.Contains(got, "STORY_COVER_ALT_MISSING") {
		t.Errorf("no description: %v", got)
	}
	hidden := storyPage(&Story{On: true})
	hidden.Hidden = true
	for name, pg := range map[string]Page{"off": storyPage(&Story{}), "ready": storyPage(&Story{On: true, Cover: Section{AssetID: goodID, Alt: "A hat"}}), "hidden": hidden} {
		if got := strings.Join(check(pg), ","); strings.Contains(got, "STORY") {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// The Journal is a page to link to only while a story is on the store.
func TestJournalLink(t *testing.T) {
	hidden := storyPage(&Story{On: true})
	hidden.Hidden = true
	for name, tc := range map[string]struct {
		pg   Page
		want bool
	}{"on": {storyPage(&Story{On: true}), true}, "off": {storyPage(&Story{}), false}, "hidden": {hidden, false}, "no story": {storyPage(nil), false}} {
		payload := map[string]any{"pages": pagesMap(PagesDoc{List: []Page{tc.pg}})}
		live, err := pagesFor(nil, payload).live(t.Context(), "/journal")
		if err != nil || live != tc.want {
			t.Errorf("%s: live %v %v", name, live, err)
		}
		if _, offered := hrefs(linkTargets(payload, nil, nil, noThumb))["/journal"]; offered != tc.want {
			t.Errorf("%s: offered %v", name, offered)
		}
	}
}

// Every part of a story shows in the history, and a page without one reads as it always did.
func TestStoryInHistory(t *testing.T) {
	flat := func(s *Story) string {
		out := map[string]any{}
		pagesFlat(PagesDoc{List: []Page{storyPage(s)}}, out)
		return str(out[flatTextPrefix+"p_aaaa"]) + str(out["pages_media"])
	}
	if strings.Contains(flat(nil), "journal") {
		t.Error("a page without a story mentions the Journal")
	}
	full := Story{On: true, Date: "2027-01-12", Excerpt: "How to measure.", Cover: Section{AssetID: goodID, Alt: "A hat"}}
	seen := map[string]bool{flat(&full): true}
	for _, change := range []func(*Story){
		func(s *Story) { s.On = false }, func(s *Story) { s.Date = "2027-01-13" }, func(s *Story) { s.Excerpt = "Other" },
		func(s *Story) { s.Cover.Alt = "Other" }, func(s *Story) { s.Cover.AssetID = "" }, func(s *Story) { s.Cover.Focus = &Focus{X: 1, Y: 2} },
	} {
		s := full
		change(&s)
		if v := flat(&s); seen[v] {
			t.Errorf("a change does not show: %+v", s)
		} else {
			seen[v] = true
		}
	}
}

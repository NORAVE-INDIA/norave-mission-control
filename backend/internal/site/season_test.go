package site

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// The usual dates of one season, as the Season screen sends them (IST), and the same moments as they are stored.
var (
	christmasDates = SeasonDates{From: "2026-12-20T00:00:00+05:30", To: "2026-12-31T23:59:00+05:30"}
	newYearDates   = SeasonDates{From: "2027-01-01T00:00:00+05:30", To: "2027-01-10T23:59:00+05:30"}
)

func datedSeason() Season {
	s := defaultSeason()
	s.Look, s.Christmas, s.NewYear = seasonByDates, christmasDates, newYearDates
	return s
}

// stored is a season as it comes back from the database.
func stored(t *testing.T, in Season) map[string]any {
	t.Helper()
	v, bad := checkSeason(in)
	if len(bad) != 0 {
		t.Fatalf("refused: %v", bad)
	}
	out := map[string]any{}
	if err := json.Unmarshal(mustJSON(map[string]any{"season": v}), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCheckSeason(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(*Season)
		field string // "" when it is fine
		says  string
	}{
		{"off as it starts", func(s *Season) { *s = defaultSeason() }, "", ""},
		{"by dates, one minute apart", func(*Season) {}, "", ""},
		{"christmas alone", func(s *Season) { s.NewYear = SeasonDates{} }, "", ""},
		{"by hand with no dates", func(s *Season) { s.Look, s.Christmas, s.NewYear = seasonChristmas, SeasonDates{}, SeasonDates{} }, "", ""},
		{"a look nobody made", func(s *Season) { s.Look = "diwali" }, "season.look", "Pick"},
		{"by dates with no dates", func(s *Season) { s.Christmas, s.NewYear = SeasonDates{}, SeasonDates{} }, "season.look", "dates"},
		{"no end", func(s *Season) { s.Christmas.To = "" }, "season.christmas.to", "end"},
		{"no start", func(s *Season) { s.NewYear.From = "" }, "season.new_year.from", "start"},
		{"half filled is refused while off too", func(s *Season) { s.Look, s.Christmas.To = seasonOff, "" }, "season.christmas.to", "end"},
		{"backwards", func(s *Season) { s.Christmas.To = "2026-12-19T00:00:00+05:30" }, "season.christmas.to", "after"},
		{"ends as it starts", func(s *Season) { s.Christmas.To = s.Christmas.From }, "season.christmas.to", "after"},
		{"not a date", func(s *Season) { s.Christmas.From = "Friday" }, "season.christmas.from", "date"},
		{"overlapping by a minute", func(s *Season) { s.Christmas.To = newYearDates.From }, "season.new_year.from", "same time"},
		{"strength", func(s *Season) { s.Strength = "loud" }, "season.strength", "Quiet"},
		{"ledge", func(s *Season) { s.Ledge = "../belt" }, "season.ledge", "list"},
		{"midnight piece", func(s *Season) { s.Midnight.Product = "Belt!" }, "season.midnight.product", "list"},
		{"headline too long", func(s *Season) { s.Words.Christmas.Headline = strings.Repeat("a", 61) }, "season.words.christmas.headline", "60"},
		{"headline may lean a word", func(s *Season) { s.Words.Christmas.Headline = "The Night Before *2027*" }, "", ""},
		{"line too long", func(s *Season) { s.Words.NewYear.Line = strings.Repeat("a", 161) }, "season.words.new_year.line", "160"},
		{"closing line too long", func(s *Season) { s.Words.Christmas.Closing = strings.Repeat("a", 81) }, "season.words.christmas.closing", "80"},
		{"ribbon words too long", func(s *Season) { s.Words.NewYear.Ribbon = strings.Repeat("a", 61) }, "season.words.new_year.ribbon", "60"},
		{"button too long", func(s *Season) { s.Words.NewYear.Button = strings.Repeat("a", 31) }, "season.words.new_year.button", "30"},
		{"her words are checked too", func(s *Season) { s.WordsWomen.Christmas.Headline = strings.Repeat("a", 61) }, "season.words_women.christmas.headline", "60"},
		{"only on the men's side", func(s *Season) { s.MenOnly = true }, "", ""},
		{"control character", func(s *Season) { s.Words.NewYear.Button = "Go\x00" }, "season.words.new_year.button", "special"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := datedSeason()
			tt.edit(&s)
			_, bad := checkSeason(s)
			if tt.field == "" {
				if len(bad) != 0 {
					t.Fatalf("refused: %v", bad)
				}
				return
			}
			if len(bad) != 1 || !strings.Contains(bad[tt.field], tt.says) || bad[tt.field] == "" {
				t.Fatalf("bad = %v, want only %s with %q", bad, tt.field, tt.says)
			}
		})
	}
}

// Seconds are dropped and every zone is stored as the same moment, so the same dates never read as a change.
func TestSeasonDatesAreKeptToTheMinute(t *testing.T) {
	a, b := datedSeason(), datedSeason()
	a.Christmas.From, b.Christmas.From = "2026-12-20T00:00:41+05:30", "2026-12-19T18:30:00.000Z"
	if ra, rb := seasonOf(stored(t, a)), seasonOf(stored(t, b)); ra != rb || ra.Christmas.From != "2026-12-19T18:30:00Z" {
		t.Errorf("%+v and %+v", ra.Christmas, rb.Christmas)
	}
}

func TestSeasonOf(t *testing.T) {
	// A site from before the season, or a value this build does not know, is the everyday store with everything ready.
	for _, p := range []map[string]any{{}, {"season": nil}, {"season": "yes"}, {"season": map[string]any{"look": "diwali", "strength": 4.0}}} {
		if got := seasonOf(p); got != defaultSeason() {
			t.Errorf("seasonOf(%v) = %+v", p, got)
		}
	}
	// A setting added later reads as its default, never as switched off.
	got := seasonOf(map[string]any{"season": map[string]any{"look": "christmas", "where": map[string]any{"rail": false}}})
	if got.Look != seasonChristmas || got.Where.Rail || !got.Where.Home || !got.Evening || !got.Midnight.On || got.MenOnly {
		t.Errorf("read %+v", got)
	}
}

func TestSeasonAllowed(t *testing.T) {
	owner, admin, editor := Actor{Role: "owner"}, Actor{Role: "admin"}, Actor{Role: "editor"}
	base := stored(t, datedSeason())
	words := datedSeason()
	words.Words.Christmas.Headline = "Quiet lights"
	off := datedSeason()
	off.Look = seasonOff
	evening := datedSeason()
	evening.Evening = false
	hers, menOnly := datedSeason(), datedSeason()
	hers.WordsWomen.NewYear.Line = "Begin it beautifully dressed."
	menOnly.MenOnly = true
	tests := []struct {
		name  string
		actor Actor
		base  map[string]any
		next  *Season
		ok    bool
	}{
		{"owner turns it off", owner, base, &off, true},
		{"admin turns it off", admin, base, &off, true},
		{"editor refused", editor, base, &off, false},
		{"editor refused on a smaller setting", editor, base, &evening, false},
		{"editor refused on a first draft", editor, map[string]any{}, &words, false},
		{"editor changes the words", editor, base, &words, true},
		{"editor changes her words", editor, base, &hers, true},
		{"editor refused on keeping it off her side", editor, base, &menOnly, false},
		{"editor leaves it out", editor, base, nil, true},
		{"viewer refused", Actor{Role: "viewer"}, base, &off, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parts := map[string]any{}
			if tt.next != nil {
				parts["season"], _ = checkSeason(*tt.next)
			}
			err := seasonAllowed(tt.actor, tt.base, parts)
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v, want ok %v", err, tt.ok)
			}
			var p *httpapi.Problem
			if err != nil && (!errors.As(err, &p) || p.Status != http.StatusForbidden || p.Fields["season"] == "") {
				t.Errorf("refusal = %#v", err)
			}
		})
	}
}

// Bringing back an old version brings back its words, never its look or its dates.
func TestRestoreNeverTurnsASeasonOn(t *testing.T) {
	old := datedSeason()
	old.Look, old.Words.NewYear.Line = seasonNewYear, "Old line"
	now := defaultSeason()
	now.Words.NewYear.Line = "Today's line"
	got := seasonOf(restoredPayload(stored(t, now), nil, stored(t, old)))
	if got.Look != seasonOff || got.Christmas != (SeasonDates{}) || got.Words.NewYear.Line != "Old line" {
		t.Errorf("restored %+v", got)
	}
	if got := seasonOf(restoredPayload(stored(t, datedSeason()), nil, map[string]any{})); got != seasonOf(stored(t, datedSeason())) {
		t.Errorf("a version from before the season moved it: %+v", got)
	}
	// A version from before the lights reached the women's side has no words of hers to bring back.
	now.WordsWomen.Christmas.Headline = "Hers today"
	before := stored(t, old)
	delete(before["season"].(map[string]any), "words_women")
	if got := seasonOf(restoredPayload(stored(t, now), nil, before)); got.WordsWomen != now.WordsWomen || got.Words.NewYear.Line != "Old line" {
		t.Errorf("an older version emptied her words: %+v", got)
	}
}

func TestSeasonHistory(t *testing.T) {
	was, now := map[string]any{}, map[string]any{}
	partsFlat(map[string]any{}, was)
	s := datedSeason()
	s.Where.Rail, s.Ledge, s.Words.Christmas.Button = false, "black-croc-leather-belt", "Step in"
	partsFlat(stored(t, s), now)
	want := []string{"season_look", "season_christmas_dates", "season_new_year_dates", "season_where", "season_ledge", "season_christmas_button"}
	if got := changedFields(was, now); !reflect.DeepEqual(got, want) {
		t.Errorf("changed %v, want %v", got, want)
	}
	if got := now["season_christmas_dates"]; got != "20 Dec 2026, 12:00 AM to 31 Dec 2026, 11:59 PM" {
		t.Errorf("dates read %q", got)
	}
	if was["season_look"] != "Off" || was["season_where"] != "Everywhere" || now["season_where"] != "Home, Product page, Buttons, Header line" {
		t.Errorf("look %q, where %q then %q", was["season_look"], was["season_where"], now["season_where"])
	}
	labels := publish.FieldKeys(publish.SiteFields)
	for _, k := range seasonKeys {
		if _, ok := now[k]; !ok || !contains(labels, k) {
			t.Errorf("%s is missing from the flat fields or publish.SiteFields", k)
		}
	}
	// The same season saved twice is not a change to publish.
	again := map[string]any{}
	partsFlat(stored(t, s), again)
	if !sameFlat(now, again) {
		t.Error("the same season reads as a change")
	}
}

func TestSeasonReadiness(t *testing.T) {
	ist := func(s string) time.Time {
		at, err := time.Parse(time.RFC3339, s+"+05:30")
		if err != nil {
			t.Fatal(err)
		}
		return at
	}
	good := dbq.SeasonPieceRow{OnStore: true, CanBuy: true, SeeThrough: true}
	hand := datedSeason()
	hand.Look = seasonChristmas
	pieces := datedSeason()
	pieces.Ledge, pieces.Midnight.Product = "hat", "belt"
	midnightOff := pieces
	midnightOff.Midnight.On = false
	tests := []struct {
		name  string
		in    Season
		now   string
		piece dbq.SeasonPieceRow
		want  []string
	}{
		{"off says nothing", func() Season { s := pieces; s.Look = seasonOff; return s }(), "2026-12-26T10:00:00", dbq.SeasonPieceRow{}, []string{}},
		{"by dates, still running", datedSeason(), "2026-12-26T10:00:00", good, []string{"SEASON_BY_DATES"}},
		{"the last minute still counts", datedSeason(), "2027-01-10T23:59:30", good, []string{"SEASON_BY_DATES"}},
		{"by dates, all over", datedSeason(), "2027-01-11T00:00:00", good, []string{"SEASON_OVER"}},
		{"by hand has no end", hand, "2026-12-26T10:00:00", good, []string{"SEASON_NO_END"}},
		{"pieces fine", pieces, "2026-12-26T10:00:00", good, []string{"SEASON_BY_DATES"}},
		{"pieces gone", pieces, "2026-12-26T10:00:00", dbq.SeasonPieceRow{}, []string{"SEASON_BY_DATES", "SEASON_LEDGE_GONE", "SEASON_MIDNIGHT_GONE"}},
		{"sold out, flat photo", pieces, "2026-12-26T10:00:00", dbq.SeasonPieceRow{OnStore: true}, []string{"SEASON_BY_DATES", "SEASON_LEDGE_PHOTO", "SEASON_MIDNIGHT_SOLD"}},
		{"midnight switched off is not checked", midnightOff, "2026-12-26T10:00:00", dbq.SeasonPieceRow{}, []string{"SEASON_BY_DATES", "SEASON_LEDGE_GONE"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items, err := seasonReadiness(tt.in, ist(tt.now), func(string) (dbq.SeasonPieceRow, error) { return tt.piece, nil })
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, it := range items {
				got = append(got, it.Code)
				if it.Level != levelWarning || it.Section != "season" || it.Message == "" {
					t.Errorf("%+v must be a warning on the season", it)
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
	if _, err := seasonReadiness(pieces, ist("2026-12-26T10:00:00"), func(string) (dbq.SeasonPieceRow, error) { return dbq.SeasonPieceRow{}, errors.New("down") }); err == nil {
		t.Error("a database that does not answer must not read as fine")
	}
}

// A piece picked for midnight and then switched off with it must not stay behind: the diff cannot show it, and an
// editor's word change would be refused over it.
func TestSeasonMidnightOffDropsItsPiece(t *testing.T) {
	s := defaultSeason()
	s.Midnight = SeasonMidnight{On: false, Product: "black-croc"}
	saved, bad := checkSeason(s)
	if len(bad) != 0 || saved.(Season).Midnight.Product != "" {
		t.Errorf("saved %+v, errors %v", saved, bad)
	}
	old, clean := map[string]any{"season": s}, map[string]any{"season": saved}
	if err := seasonAllowed(Actor{Role: "editor"}, old, clean); err != nil {
		t.Errorf("an editor is refused over a piece nobody sees: %v", err)
	}
}

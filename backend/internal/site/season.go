package site

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The season (FESTIVE-WINDOW-PLAN.md, W2): the store's Christmas and New Year look, by hand or by its dates, where it
// shows, the pieces it shows and its words. The store reads the payload key "season" (store frontend v2/season). Only
// owners and admins move anything but the words (store.design), and a version restore brings back only the words, so
// nobody turns Christmas on in March by accident.

const (
	seasonOff       = "off"
	seasonChristmas = "christmas"
	seasonNewYear   = "new_year"
	seasonByDates   = "dates"

	seasonFull  = "full"
	seasonQuiet = "quiet"
)

// seasonNames and strengthNames are the choices as people read them in the history and the diff.
var (
	seasonNames   = map[string]string{seasonOff: "Off", seasonChristmas: "Christmas", seasonNewYear: "New Year", seasonByDates: "By dates"}
	strengthNames = map[string]string{seasonFull: "Full", seasonQuiet: "Quiet"}
)

const seasonRefused = "Only owners and admins switch a season on or change its dates."

// SeasonDates is when one look runs: both moments (RFC 3339, kept to the minute) or neither. The minute it ends is part
// of it, so 11:59 PM and the next look's 12:00 AM leave no gap.
type SeasonDates struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// SeasonWhere is each place the lights can show, switched alone.
type SeasonWhere struct {
	Home    bool `json:"home"`
	Rail    bool `json:"rail"`
	Product bool `json:"product"`
	Buttons bool `json:"buttons"`
	Header  bool `json:"header"`
}

// SeasonMidnight is the moment on the last night of the year, and the piece its button opens (a product's address, or
// empty for the opening's own link).
type SeasonMidnight struct {
	On      bool   `json:"on"`
	Product string `json:"product"`
}

// SeasonWords is one look's words: three on the opening, the closing line at the foot of the store's pages, and the
// greetings on the ribbon across the top corner of every page (with / between them). An empty one is the store's own.
type SeasonWords struct {
	Headline string `json:"headline"`
	Line     string `json:"line"`
	Button   string `json:"button"`
	Closing  string `json:"closing"`
	Ribbon   string `json:"ribbon"`
}

// SeasonWordSet is the words of both looks, on one side of the store.
type SeasonWordSet struct {
	Christmas SeasonWords `json:"christmas"`
	NewYear   SeasonWords `json:"new_year"`
}

// Season is the whole part, as the editor shows it, saves it and the payload stores it. Ledge is the piece in the
// window (a product's address), or empty for the house hat. MenOnly keeps the whole season off the women's side, which
// otherwise wears it too, in its own lights and with WordsWomen.
type Season struct {
	Look      string         `json:"look"`
	Christmas SeasonDates    `json:"christmas"`
	NewYear   SeasonDates    `json:"new_year"`
	Strength  string         `json:"strength"`
	Where     SeasonWhere    `json:"where"`
	Ledge     string         `json:"ledge"`
	Midnight  SeasonMidnight `json:"midnight"`
	Evening   bool           `json:"evening"`
	Words     SeasonWordSet  `json:"words"`

	MenOnly    bool          `json:"men_only"`
	WordsWomen SeasonWordSet `json:"words_women"`
}

// defaultSeason is the season nobody touched: off, with everything ready for the day it is switched on.
func defaultSeason() Season {
	return Season{Look: seasonOff, Strength: seasonFull, Where: SeasonWhere{true, true, true, true, true}, Midnight: SeasonMidnight{On: true}, Evening: true}
}

// seasonWords and seasonWordsWomen are the store's own words for both looks on each side, put back by Restore default.
// The store shows the same ones for an empty word (lib/season-words.ts there).
// shortcut: the years are written in, so change them on both sides before next December.
var seasonWords = SeasonWordSet{
	Christmas: SeasonWords{Headline: "The Night Before *2027*", Line: "A house of western couture, open through the holidays.", Button: "Step inside", Closing: "See you as the year turns.", Ribbon: "Merry Christmas / Happy New Year"},
	NewYear:   SeasonWords{Headline: "A New Year, a New *House*", Line: "Happy New Year from NORAVÉ. The doors are open.", Button: "See the first piece", Closing: "Here is to a good year.", Ribbon: "Happy New Year / Welcome, 2027"},
}
var seasonWordsWomen = SeasonWordSet{
	Christmas: SeasonWords{Headline: "The Night Wears *Pearls*", Line: "Fine leather and a little sparkle, open through the holidays.", Button: "Step inside", Closing: "Keep a little of it for January.", Ribbon: "Merry Christmas / Happy New Year"},
	NewYear:   SeasonWords{Headline: "First Look of *2027*", Line: "Happy New Year from NORAVÉ. Begin it beautifully dressed.", Button: "See the first piece", Closing: "Here is to everything ahead.", Ribbon: "Happy New Year / Welcome, 2027"},
}

// Limits of the season's words, in letters a shopper reads. The button keeps the home button's limit.
const (
	maxSeasonHeadline = 60
	maxSeasonLine     = 160
	maxSeasonClosing  = 80
	maxSeasonRibbon   = 60
)

// checkSeason validates the part and returns it as the payload stores it.
func checkSeason(in Season) (any, map[string]string) {
	bad := map[string]string{}
	if _, ok := seasonNames[in.Look]; !ok {
		bad["season.look"] = "Pick Off, Christmas, New Year or By dates."
	}
	if _, ok := strengthNames[in.Strength]; !ok {
		bad["season.strength"] = "Pick Full or Quiet."
	}
	in.Christmas = checkSeasonDates("season.christmas", in.Christmas, bad)
	in.NewYear = checkSeasonDates("season.new_year", in.NewYear, bad)
	c, n := seasonSpan(in.Christmas), seasonSpan(in.NewYear)
	switch {
	case c != nil && n != nil && !c.from.After(n.to) && !n.from.After(c.to):
		bad["season.new_year.from"] = "Christmas and New Year run at the same time. Start one after the other ends."
	case in.Look == seasonByDates && in.Christmas == (SeasonDates{}) && in.NewYear == (SeasonDates{}):
		bad["season.look"] = "Set the dates of Christmas or New Year first, or pick a look by hand."
	}
	in.Ledge, in.Midnight.Product = strings.TrimSpace(in.Ledge), strings.TrimSpace(in.Midnight.Product)
	if !in.Midnight.On {
		// No piece without the moment: a hidden one would read as a change nobody can see.
		in.Midnight.Product = ""
	}
	for field, slug := range map[string]string{"season.ledge": in.Ledge, "season.midnight.product": in.Midnight.Product} {
		if slug != "" && !catalog.ValidSlug(slug) {
			bad[field] = "Choose a piece from the list."
		}
	}
	checkSeasonWords("season.words.christmas.", &in.Words.Christmas, bad)
	checkSeasonWords("season.words.new_year.", &in.Words.NewYear, bad)
	checkSeasonWords("season.words_women.christmas.", &in.WordsWomen.Christmas, bad)
	checkSeasonWords("season.words_women.new_year.", &in.WordsWomen.NewYear, bad)
	return in, bad
}

// checkSeasonDates checks one look's dates and returns them to the minute, in one zone, so the same dates never read as
// a change.
func checkSeasonDates(field string, in SeasonDates, bad map[string]string) SeasonDates {
	switch {
	case in == SeasonDates{}:
		return in
	case in.From == "":
		bad[field+".from"] = "Set the start too, or clear the end."
		return in
	case in.To == "":
		bad[field+".to"] = "Set the end too, or clear the start."
		return in
	}
	moments := map[string]*string{".from": &in.From, ".to": &in.To}
	fine := true
	for key, v := range moments {
		at, err := time.Parse(time.RFC3339, *v)
		if err != nil {
			bad[field+key], fine = "Pick a date and a time.", false
			continue
		}
		*v = at.UTC().Truncate(time.Minute).Format(time.RFC3339)
	}
	if s := seasonSpan(in); fine && !s.to.After(s.from) {
		bad[field+".to"] = "The end must be after the start."
	}
	return in
}

func checkSeasonWords(field string, w *SeasonWords, bad map[string]string) {
	for _, f := range []struct {
		key, name string
		v         *string
		max       int
		plain     bool
	}{{"headline", "headline", &w.Headline, maxSeasonHeadline, false}, {"line", "line", &w.Line, maxSeasonLine, false}, {"button", "button text", &w.Button, maxButtonLabel, true}, {"closing", "closing line", &w.Closing, maxSeasonClosing, false}, {"ribbon", "ribbon words", &w.Ribbon, maxSeasonRibbon, true}} {
		text, ok := catalog.CleanText(*f.v, false)
		switch {
		case !ok:
			bad[field+f.key] = "Remove the special characters."
		case f.plain && utf8.RuneCountInString(text) > f.max:
			bad[field+f.key] = fmt.Sprintf("Keep the %s to %d characters or fewer.", f.name, f.max)
		case !f.plain:
			if msg := markdownField(text, mdLine, f.name, f.max); msg != "" {
				bad[field+f.key] = msg
			}
		}
		*f.v = text
	}
}

// seasonOf reads the season of a payload. What is missing reads as its default; a look or strength this build does not
// know, and a part of the wrong shape, read as the everyday store, as the store reads them.
func seasonOf(payload map[string]any) Season {
	s := defaultSeason()
	if err := json.Unmarshal(mustJSON(payload["season"]), &s); err != nil {
		return defaultSeason()
	}
	if _, ok := seasonNames[s.Look]; !ok {
		s.Look = seasonOff
	}
	if _, ok := strengthNames[s.Strength]; !ok {
		s.Strength = seasonFull
	}
	if !s.Midnight.On {
		s.Midnight.Product = ""
	}
	return s
}

// span is one look's dates as moments, or nil when they are not both set.
type span struct{ from, to time.Time }

func seasonSpan(d SeasonDates) *span {
	from, err1 := time.Parse(time.RFC3339, d.From)
	to, err2 := time.Parse(time.RFC3339, d.To)
	if err1 != nil || err2 != nil {
		return nil
	}
	return &span{from, to}
}

// text reads the dates as people do, in IST.
func (d SeasonDates) text() string {
	s := seasonSpan(d)
	if s == nil {
		return ""
	}
	const layout = "2 Jan 2006, 3:04 PM"
	return s.from.In(ist).Format(layout) + " to " + s.to.In(ist).Format(layout)
}

// guarded is everything but the words: what only owners and admins move.
func (s Season) guarded() Season {
	s.Words, s.WordsWomen = SeasonWordSet{}, SeasonWordSet{}
	return s
}

// seasonAllowed refuses a save or a publish that moves anything but the words by someone without store.design.
func seasonAllowed(actor Actor, base, parts map[string]any) error {
	if _, sent := parts["season"]; !sent || seasonOf(parts).guarded() == seasonOf(base).guarded() || auth.Can(actor.Role, auth.PermStoreDesign) {
		return nil
	}
	return &httpapi.Problem{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: seasonRefused, Fields: map[string]string{"season": seasonRefused}}
}

// seasonKeys are the readable fields of the season in the history and the diff. The first nine are guarded.
var seasonKeys = []string{"season_look", "season_christmas_dates", "season_new_year_dates", "season_strength", "season_where", "season_ledge",
	"season_midnight", "season_evening", "season_women", "season_christmas_headline", "season_christmas_line", "season_christmas_button", "season_christmas_closing", "season_christmas_ribbon",
	"season_new_year_headline", "season_new_year_line", "season_new_year_button", "season_new_year_closing", "season_new_year_ribbon",
	"season_women_christmas_headline", "season_women_christmas_line", "season_women_christmas_button", "season_women_christmas_closing", "season_women_christmas_ribbon",
	"season_women_new_year_headline", "season_women_new_year_line", "season_women_new_year_button", "season_women_new_year_closing", "season_women_new_year_ribbon"}

// seasonFlat adds the season as readable fields for the history and the diff.
func seasonFlat(s Season, out map[string]any) {
	out["season_look"], out["season_strength"] = seasonNames[s.Look], strengthNames[s.Strength]
	out["season_christmas_dates"], out["season_new_year_dates"] = s.Christmas.text(), s.NewYear.text()
	var on []string
	places := []struct {
		on   bool
		name string
	}{{s.Where.Home, "Home"}, {s.Where.Rail, "Trending rail"}, {s.Where.Product, "Product page"}, {s.Where.Buttons, "Buttons"}, {s.Where.Header, "Header line"}}
	for _, p := range places {
		if p.on {
			on = append(on, p.name)
		}
	}
	switch len(on) {
	case 0:
		out["season_where"] = "Nowhere"
	case len(places):
		out["season_where"] = "Everywhere"
	default:
		out["season_where"] = strings.Join(on, ", ")
	}
	out["season_ledge"] = s.Ledge
	switch {
	case !s.Midnight.On:
		out["season_midnight"] = "Off"
	case s.Midnight.Product == "":
		out["season_midnight"] = "On"
	default:
		out["season_midnight"] = "On, opens " + s.Midnight.Product
	}
	out["season_evening"] = "Off"
	if s.Evening {
		out["season_evening"] = "On"
	}
	out["season_women"] = "On"
	if s.MenOnly {
		out["season_women"] = "Off"
	}
	for look, w := range map[string]SeasonWords{"christmas": s.Words.Christmas, "new_year": s.Words.NewYear, "women_christmas": s.WordsWomen.Christmas, "women_new_year": s.WordsWomen.NewYear} {
		out["season_"+look+"_headline"], out["season_"+look+"_line"], out["season_"+look+"_button"] = w.Headline, w.Line, w.Button
		out["season_"+look+"_closing"], out["season_"+look+"_ribbon"] = w.Closing, w.Ribbon
	}
}

// seasonMoved is the season before and after a publish for the audit log, old and new values by name, or nil when only
// its words or nothing of it changed.
func seasonMoved(before, after map[string]any) (was, now map[string]any) {
	a, b := seasonOf(before).guarded(), seasonOf(after).guarded()
	if a == b {
		return nil, nil
	}
	was, now = map[string]any{}, map[string]any{}
	seasonFlat(a, was)
	seasonFlat(b, now)
	for k := range was {
		if was[k] == now[k] {
			delete(was, k)
			delete(now, k)
		}
	}
	return was, now
}

// seasonReadiness says what shoppers will see once the season is published, and what is wrong with its pieces. All of it
// is advice: nothing here holds a publish back. piece reads one product by its address.
func seasonReadiness(s Season, now time.Time, piece func(slug string) (dbq.SeasonPieceRow, error)) ([]Item, error) {
	if s.Look == seasonOff {
		return nil, nil
	}
	var out []Item
	warn := func(code, message string) { out = append(out, Item{code, message, "season", levelWarning}) }
	if s.Look != seasonByDates {
		warn("SEASON_NO_END", fmt.Sprintf("The %s look is on by hand, so it stays until someone turns it off.", seasonNames[s.Look]))
	} else {
		var ahead []string
		for _, l := range []struct {
			name  string
			dates SeasonDates
		}{{"Christmas", s.Christmas}, {"New Year", s.NewYear}} {
			if d := seasonSpan(l.dates); d != nil && now.Before(d.to.Add(time.Minute)) {
				ahead = append(ahead, l.name+" from "+l.dates.text())
			}
		}
		if len(ahead) == 0 {
			warn("SEASON_OVER", "Every date of the season has passed, so shoppers see the everyday store.")
		} else {
			warn("SEASON_BY_DATES", "The store changes its look by itself: "+strings.Join(ahead, ", then ")+".")
		}
	}
	if s.Ledge != "" {
		p, err := piece(s.Ledge)
		switch {
		case err != nil:
			return nil, err
		case !p.OnStore:
			warn("SEASON_LEDGE_GONE", "The piece in the window is not on the store, so the house hat stands there.")
		case !p.SeeThrough:
			warn("SEASON_LEDGE_PHOTO", "The piece in the window has no see-through photo, so the house hat stands there.")
		}
	}
	if s.Midnight.On && s.Midnight.Product != "" {
		p, err := piece(s.Midnight.Product)
		switch {
		case err != nil:
			return nil, err
		case !p.OnStore:
			warn("SEASON_MIDNIGHT_GONE", "The midnight piece is not on the store, so its button opens the home page's own link.")
		case !p.CanBuy:
			warn("SEASON_MIDNIGHT_SOLD", "The midnight piece cannot be bought right now. Add stock or open a batch before midnight.")
		}
	}
	return out, nil
}

package campaigns

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

func TestCodeFrom(t *testing.T) {
	tests := []struct{ title, want string }{
		{"Winter Barn Edit", "winter-barn-edit"},
		{"  Diwali: 20% off!! ", "diwali-20-off"},
		{"NORAVÉ x Belts", "norav-x-belts"},
		{"ਪੰਜਾਬ", "campaign"},
		{strings.Repeat("ab-", 40), strings.TrimRight(strings.Repeat("ab-", 20), "-")},
	}
	for _, tt := range tests {
		got := CodeFrom(tt.title)
		if got != tt.want {
			t.Errorf("CodeFrom(%q) = %q, want %q", tt.title, got, tt.want)
		}
		if !codeShape.MatchString(got) {
			t.Errorf("CodeFrom(%q) = %q does not fit the store's code shape", tt.title, got)
		}
	}
}

func date(s string) pgtype.Date {
	t, _ := time.ParseInLocation(time.DateOnly, s, gst.IST)
	return pgtype.Date{Time: t, Valid: true}
}

func TestStateOf(t *testing.T) {
	now := time.Date(2026, 12, 9, 17, 30, 0, 0, time.UTC) // 11:00 PM IST on 9 Dec
	tests := []struct {
		name         string
		starts, ends pgtype.Date
		want         string
	}{
		{"no dates", pgtype.Date{}, pgtype.Date{}, StateDraft},
		{"starts tomorrow", date("2026-12-10"), pgtype.Date{}, StateScheduled},
		{"starts today", date("2026-12-09"), date("2026-12-20"), StateLive},
		{"no end", date("2026-12-01"), pgtype.Date{}, StateLive},
		{"ends today", date("2026-12-01"), date("2026-12-09"), StateLive},
		{"ended yesterday", date("2026-12-01"), date("2026-12-08"), StateEnded},
	}
	for _, tt := range tests {
		if got := stateOf(tt.starts, tt.ends, false, now); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.name, got, tt.want)
		}
	}
	// An email waiting for its time makes a campaign with no dates scheduled; dates still decide the rest.
	if got := stateOf(pgtype.Date{}, pgtype.Date{}, true, now); got != StateScheduled {
		t.Errorf("no dates, an email waiting: %s, want scheduled", got)
	}
	if got := stateOf(date("2026-12-01"), pgtype.Date{}, true, now); got != StateLive {
		t.Errorf("live, an email waiting: %s, want live", got)
	}
	// Half past midnight IST on 10 Dec is still 9 Dec in UTC: a campaign starting on the 10th is live.
	if got := stateOf(date("2026-12-10"), pgtype.Date{}, false, time.Date(2026, 12, 9, 19, 0, 0, 0, time.UTC)); got != StateLive {
		t.Errorf("IST day: %s, want live", got)
	}
}

func TestCheck(t *testing.T) {
	id := "6f1c2b9e-1d2a-4c3b-9e8f-0a1b2c3d4e5f"
	ok := Input{Title: " Winter Barn ", Offer: "Belts for the cold", StartsOn: "2026-12-10", EndsOn: "2026-12-20", ThumbAssetID: strings.ToUpper(id), ProductIDs: []string{id}}
	c, bad := check(ok)
	if len(bad) > 0 {
		t.Fatalf("a good campaign was refused: %v", bad)
	}
	if c.title != "Winter Barn" || *c.thumb != id || c.code != "" {
		t.Errorf("cleaned = %+v", c)
	}
	tests := []struct {
		name  string
		edit  func(*Input)
		field string
	}{
		{"no title", func(i *Input) { i.Title = "  " }, "title"},
		{"long title", func(i *Input) { i.Title = strings.Repeat("a", MaxTitle+1) }, "title"},
		{"two line title", func(i *Input) { i.Title = "a\nb" }, "title"},
		{"long offer", func(i *Input) { i.Offer = strings.Repeat("a", MaxOffer+1) }, "offer"},
		{"bad code", func(i *Input) { i.Code = "-winter" }, "code"},
		{"code with space", func(i *Input) { i.Code = "winter barn" }, "code"},
		{"bad day", func(i *Input) { i.StartsOn = "10/12/2026" }, "starts_on"},
		{"end without start", func(i *Input) { i.StartsOn = "" }, "starts_on"},
		{"end before start", func(i *Input) { i.EndsOn = "2026-12-09" }, "ends_on"},
		{"bad picture", func(i *Input) { i.ThumbAssetID = "photo.jpg" }, "thumb_asset_id"},
		{"piece twice", func(i *Input) { i.ProductIDs = []string{id, id} }, "product_ids"},
		{"bad piece", func(i *Input) { i.ProductIDs = []string{"x"} }, "product_ids"},
	}
	for _, tt := range tests {
		in := ok
		in.ProductIDs = append([]string(nil), ok.ProductIDs...)
		tt.edit(&in)
		if _, bad := check(in); bad[tt.field] == "" {
			t.Errorf("%s: no problem on %s, got %v", tt.name, tt.field, bad)
		}
	}
	many := ok
	many.ProductIDs = nil
	for i := 0; i <= MaxPieces; i++ {
		many.ProductIDs = append(many.ProductIDs, strings.Replace(id, "0a1b", "0a"+string(rune('a'+i))+"b", 1))
	}
	if _, bad := check(many); bad["product_ids"] == "" {
		t.Error("13 pieces were let through")
	}
	if _, bad := check(Input{Title: "A", Code: "Winter-Barn"}); len(bad) > 0 {
		t.Errorf("a code in capitals is made small, not refused: %v", bad)
	}
}

func TestEscapeLike(t *testing.T) {
	if got := escapeLike(`20%_off\`); got != `20\%\_off\\` {
		t.Errorf("escapeLike = %q", got)
	}
}

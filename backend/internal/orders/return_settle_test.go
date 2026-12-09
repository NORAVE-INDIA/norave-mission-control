package orders

import (
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// TestSettleRule (5b5): every piece is checked in first; a new size only for a piece that asked for one and came back
// fine; a piece sent back only when none of it came back fine; a refund always.
func TestSettleRule(t *testing.T) {
	str := func(s string) *string { return &s }
	n := func(i int32) *int32 { return &i }
	piece := func(reason, newSize string, qty, checked, fine int32) dbq.ReturnToSettleRow {
		return dbq.ReturnToSettleRow{ProductName: str("Ranch Boot"), Size: str("9"), Reason: str(reason), NewSize: newSize, Quantity: n(qty), Checked: checked, Fine: fine}
	}
	cases := []struct {
		name    string
		r       dbq.ReturnToSettleRow
		outcome string
		ok      bool
	}{
		{"refund a fine piece", piece("damaged", "", 1, 1, 1), "refund", true},
		{"refund a piece not fine", piece("damaged", "", 1, 1, 0), "refund", true},
		{"not all checked in", piece("size", "10", 2, 1, 1), "refund", false},
		{"new size, fine", piece("size", "10", 1, 1, 1), "new_size", true},
		{"new size, not asked", piece("damaged", "", 1, 1, 1), "new_size", false},
		{"new size, not fine", piece("size", "10", 2, 2, 1), "new_size", false},
		{"send back, not fine", piece("size", "10", 1, 1, 0), "send_back", true},
		{"send back, fine", piece("damaged", "", 2, 2, 1), "send_back", false},
	}
	for _, c := range cases {
		if got := settleRule(c.r, c.outcome); (got == "") != c.ok {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	if got := settleRule(piece("size", "10", 2, 1, 1), "refund"); got != "Check in every piece of Ranch Boot, 9 first." {
		t.Errorf("words: %q", got)
	}
}

func TestCreditWhy(t *testing.T) {
	for _, c := range []struct {
		lines []SettlePiece
		want  string
	}{
		{[]SettlePiece{{Outcome: "refund"}, {Outcome: "send_back"}}, "Return R-12: pieces given back and refunded"},
		{[]SettlePiece{{Outcome: "new_size"}}, "Return R-12: exchanged for another size"},
		{[]SettlePiece{{Outcome: "new_size"}, {Outcome: "refund"}}, "Return R-12: pieces given back, refunded and exchanged for another size"},
	} {
		if got := creditWhy("R-12", c.lines); got != c.want {
			t.Errorf("creditWhy = %q; want %q", got, c.want)
		}
	}
}

func TestStoreCode(t *testing.T) {
	if got := storeCode([]byte(`{"error":{"code":"SIZE_GONE","message":"x"}}`)); got != "SIZE_GONE" {
		t.Errorf("storeCode = %q", got)
	}
	if got := storeCode([]byte(`not json`)); got != "" {
		t.Errorf("storeCode of junk = %q", got)
	}
}

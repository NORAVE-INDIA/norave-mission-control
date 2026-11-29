package people

import (
	"os"
	"strings"
	"testing"
)

// batchRule is who is on Every new batch: they said yes to every batch themselves, through a signup or their account.
const batchRule = "c.contact_ok AND (c.signup_page IS NOT NULL OR (c.signed_up_at IS NOT NULL AND c.contact_ok_at IS NOT NULL))"

// TestBatchRuleIsTheSameEverywhere: the People list, the counts, the days and the download each carry the rule, so a
// change to one copy that misses another would make the screen and the downloaded file disagree.
func TestBatchRuleIsTheSameEverywhere(t *testing.T) {
	raw, err := os.ReadFile("../../db/queries/people.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(raw)
	if n := strings.Count(sql, batchRule); n != 4 {
		t.Errorf("the Every new batch rule appears %d times, want 4 (list, counts, days, download)", n)
	}
	// Any other spelling of the rule (one copy edited, the rest not) shows up as an extra "contact_ok AND (".
	if n := strings.Count(sql, "c.contact_ok AND ("); n != 4 {
		t.Errorf("found %d rules starting with contact_ok, want the same 4", n)
	}
}

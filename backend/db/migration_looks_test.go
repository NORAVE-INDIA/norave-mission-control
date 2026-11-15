package db

import (
	"os"
	"regexp"
	"testing"
)

// The looks data step must only carry over looks whose owner product is live, as the old
// product_looks_v1 view did, and must filter before the LIMIT so dead owners use no slot.
func TestLooksMigrationOnlyMigratesLiveOwners(t *testing.T) {
	b, err := os.ReadFile("migrations/00027_looks.sql")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?s)FROM catalog\.product_looks pl.*?WHERE p\.status = 'active' AND p\.deleted_at IS NULL\s+ORDER BY.*?LIMIT 24`)
	if !re.Match(b) {
		t.Fatal("data step must filter owners to active and not deleted before ORDER BY and LIMIT 24")
	}
}

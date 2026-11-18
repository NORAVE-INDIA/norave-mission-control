package analytics

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func TestLeftBagCountsPiecesAndTodaysValue(t *testing.T) {
	at := time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)
	r := dbq.BagsLeftBehindRow{
		ID: "b1", UpdatedAt: pgtype.Timestamptz{Time: at, Valid: true}, Source: "instagram", Campaign: "launch", City: "Pune", Device: "phone",
		Lines: []byte(`[{"name":"Ranch Hat","size":"M","colour":"","quantity":2,"price_paise":349900},{"name":"A piece no longer on the store","size":"","colour":"","quantity":1,"price_paise":null}]`),
	}
	b, err := leftBag(r, true)
	if err != nil {
		t.Fatal(err)
	}
	if b.Pieces != 3 || b.ValuePaise != 699800 || len(b.Lines) != 2 || b.Lines[1].PricePaise != nil {
		t.Errorf("bag %+v", b)
	}
	if b.Source != SourceLabel("instagram", "launch") || !b.UpdatedAt.Equal(at) {
		t.Errorf("source %q updated %v", b.Source, b.UpdatedAt)
	}
	if b.SignedIn || b.PersonID != "" {
		t.Errorf("a guest bag reads as an account's: %+v", b)
	}
	if _, err := leftBag(dbq.BagsLeftBehindRow{Lines: []byte(`not json`)}, true); err == nil {
		t.Error("broken pieces must be an error, not an empty bag")
	}
}

func TestAnAccountsBagNamesItsPersonOnlyForPeopleRoles(t *testing.T) {
	r := dbq.BagsLeftBehindRow{ID: "b2", PersonID: "11111111-1111-4111-8111-111111111111", Lines: []byte(`[]`)}
	seen, err := leftBag(r, true)
	if err != nil || !seen.SignedIn || seen.PersonID != r.PersonID {
		t.Fatalf("with People = %+v, %v", seen, err)
	}
	hidden, err := leftBag(r, false)
	if err != nil || !hidden.SignedIn || hidden.PersonID != "" {
		t.Fatalf("without People = %+v, %v", hidden, err)
	}
}

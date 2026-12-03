package app

import (
	"fmt"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

func TestCollectionFactsNameOnlyLivePieces(t *testing.T) {
	c := &catalog.Collection{Name: "Felt Hats", Products: []catalog.CollectionProduct{{Name: "Ranch Hat", Status: "active"}, {Name: "Secret Launch Boot", Status: "draft"}}}
	for i := 0; i < 40; i++ {
		c.Products = append(c.Products, catalog.CollectionProduct{Name: fmt.Sprintf("Hat %d", i), Status: "active"})
	}
	f := collectionFacts(c)
	if f.Kind != "collection" || f.Pieces[0] != "Ranch Hat" || len(f.Pieces) != maxPieces {
		t.Fatalf("facts = %+v", f)
	}
	for _, p := range f.Pieces {
		if p == "Secret Launch Boot" {
			t.Fatal("a piece not on the store must never be named")
		}
	}
}

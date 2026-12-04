package db

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// TestSizeChartsDatabase: a chart is added and changed live, its change queues a store call for each live product
// showing it, the store's view shows a live product's chart and fit note, and a chart in use (linked or in an
// unpublished draft) is never deleted (Phase 4, step 4a). Only with NORAVE_DB_TESTS=1.
func TestSizeChartsDatabase(t *testing.T) {
	if os.Getenv("NORAVE_DB_TESTS") != "1" {
		t.Skip("set NORAVE_DB_TESTS=1 to run the database tests (they use the shared Neon dev branch)")
	}
	_ = godotenv.Load("../.env")
	ctx := context.Background()
	mc := connect(t, "DATABASE_URL", "mc_api")
	mig := connect(t, "MIGRATION_DATABASE_URL", "mc_migrator")
	fx := &fixtures{mig: mig}
	t.Cleanup(func() { fx.cleanup(t, mig) })
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	svc := catalog.NewService(pool, "", nil)
	owner := catalog.Actor{Name: "Test owner", Role: "owner"}

	in := catalog.SizeChartInput{Name: "test-chart " + randHex(4), Kind: "hats", Columns: []string{"Hat size", "Head (cm)"},
		Rows: [][]string{{"7", "56"}}, Note: "Measure just above the ears."}
	c, err := svc.SaveSizeChart(ctx, owner, "", in)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = mig.Exec(bg, `UPDATE catalog.products SET size_chart_id = NULL WHERE size_chart_id = $1::uuid`, c.ID)
		_, _ = mig.Exec(bg, `DELETE FROM catalog.entity_drafts WHERE payload->>'size_chart_id' = $1`, c.ID)
		_, _ = mig.Exec(bg, `DELETE FROM catalog.size_charts WHERE id = $1::uuid`, c.ID)
	})
	if _, err := svc.SaveSizeChart(ctx, catalog.Actor{Name: "Test viewer", Role: "viewer"}, "", in); err == nil {
		t.Error("a viewer added a chart")
	}
	if _, err := svc.SaveSizeChart(ctx, owner, "", in); err == nil {
		t.Error("a second chart took the same name")
	}

	// A draft product takes the chart and a fit note through the editor's own save; a chart that is not there is refused.
	edited := fx.product(t, mc, "draft", false)
	fit := "Runs half a size small"
	p, err := svc.UpdateProduct(ctx, owner, edited, catalog.ProductPatch{Version: 1,
		SizeChartID: catalog.Field[string]{Set: true, Value: &c.ID}, FitNote: catalog.Field[string]{Set: true, Value: &fit}})
	if err != nil || p.SizeChartID == nil || *p.SizeChartID != c.ID || p.FitNote != fit {
		t.Fatalf("the product's chart and fit note: %+v %v", p, err)
	}
	gone := "00000000-0000-4000-8000-000000000000"
	if _, err := svc.UpdateProduct(ctx, owner, edited, catalog.ProductPatch{Version: p.Version,
		SizeChartID: catalog.Field[string]{Set: true, Value: &gone}}); err == nil {
		t.Error("a chart that does not exist was linked")
	}
	if _, err := mig.Exec(ctx, `UPDATE catalog.products SET size_chart_id = NULL WHERE id = $1::uuid`, edited); err != nil {
		t.Fatal(err)
	}

	live := fx.product(t, mc, "active", false)
	if _, err := mig.Exec(ctx, `UPDATE catalog.products SET size_chart_id = $1::uuid, fit_note = 'Runs small' WHERE id = $2::uuid`, c.ID, live); err != nil {
		t.Fatal(err)
	}
	var kind, note string
	if err := mc.QueryRow(ctx, `SELECT chart_kind, fit_note FROM catalog_public.product_fit_v1 WHERE id = $1::uuid`, live).Scan(&kind, &note); err != nil || kind != "hats" || note != "Runs small" {
		t.Fatalf("the store's view: %q %q %v", kind, note, err)
	}

	// A change goes live and queues one store call for the live product.
	outbox := func() int {
		var n int
		if err := mc.QueryRow(ctx, `SELECT count(*) FROM ops.outbox WHERE entity_id = $1 AND event = 'product.changed'`, live).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := outbox()
	in.Version, in.Rows = c.Version, [][]string{{"7", "56"}, {"7 1/4", "58"}}
	saved, err := svc.SaveSizeChart(ctx, owner, c.ID, in)
	if err != nil || saved.Version != c.Version+1 || saved.LiveProducts != 1 || len(saved.Rows) != 2 {
		t.Fatalf("change: %+v %v", saved, err)
	}
	if outbox() != before+1 {
		t.Errorf("the live product's store call was not queued")
	}
	if _, err := svc.SaveSizeChart(ctx, owner, c.ID, in); err == nil {
		t.Error("a save over an old version was taken")
	}

	// In use: never removed while linked, nor while only an unpublished draft points at it.
	if err := svc.DeleteSizeChart(ctx, owner, c.ID); err == nil {
		t.Fatal("a linked chart was removed")
	}
	draft := fx.product(t, mc, "active", false)
	if _, err := mig.Exec(ctx, `UPDATE catalog.products SET size_chart_id = NULL WHERE id = $1::uuid`, live); err != nil {
		t.Fatal(err)
	}
	if _, err := mig.Exec(ctx, `INSERT INTO catalog.entity_drafts (entity, entity_id, payload, base_version)
	  VALUES ('product', $1::uuid, jsonb_build_object('size_chart_id', $2::text), 1)`, draft, c.ID); err != nil {
		t.Fatal(err)
	}
	if users, err := svc.SizeChartUsers(ctx, c.ID); err != nil || len(users) != 1 || users[0].ID != draft {
		t.Fatalf("users = %+v %v, want the product with the draft", users, err)
	}
	if err := svc.DeleteSizeChart(ctx, owner, c.ID); err == nil {
		t.Fatal("a chart in an unpublished draft was removed")
	}
	if _, err := mig.Exec(ctx, `DELETE FROM catalog.entity_drafts WHERE entity_id = $1::uuid`, draft); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteSizeChart(ctx, catalog.Actor{Name: "Test editor", Role: "editor"}, c.ID); err != nil {
		t.Fatalf("an unused chart was not removed: %v", err)
	}
	if err := svc.DeleteSizeChart(ctx, owner, c.ID); err == nil {
		t.Error("a removed chart was removed again")
	}
}

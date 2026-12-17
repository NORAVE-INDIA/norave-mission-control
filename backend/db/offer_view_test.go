package db

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// testOfferEndsOnTime is store issue #2: the store reads the price in force the moment it asks (variants_v3), so a
// sale ends on the second even while the live columns wait for the price switch tick, and it learns when a live sale
// ends so it can say so. The store role still cannot read the price history itself.
func testOfferEndsOnTime(t *testing.T, fx *fixtures, mc, store *pgx.Conn) {
	ctx := context.Background()
	product := fx.product(t, mc, "draft", false)
	v := fx.variant(t, product, "active", 3) // live columns ₹1,499 with an MRP of ₹1,999
	if _, err := mc.Exec(ctx, `UPDATE catalog.products SET status = 'active' WHERE id = $1::uuid`, product); err != nil {
		t.Fatalf("make the product live: %v", err)
	}
	read := func(step string) (price, mrp int64, ends *time.Time) {
		t.Helper()
		if err := store.QueryRow(ctx, `SELECT price_paise, mrp_paise, offer_ends_at FROM catalog_public.variants_v3 WHERE id = $1::uuid`, v).
			Scan(&price, &mrp, &ends); err != nil {
			t.Fatalf("%s: read variants_v3: %v", step, err)
		}
		return price, mrp, ends
	}
	want := func(step string, price, mrp int64, ends *time.Time) {
		t.Helper()
		gp, gm, ge := read(step)
		if gp != price || gm != mrp || (ge == nil) != (ends == nil) || (ge != nil && !ge.Equal(*ends)) {
			t.Errorf("%s: got price %d, MRP %d, offer end %v; want %d, %d, %v", step, gp, gm, ge, price, mrp, ends)
		}
	}
	insert := func(kind string, price, mrp int64, starts time.Time, ends *time.Time) string {
		t.Helper()
		var id string
		if err := mc.QueryRow(ctx, `INSERT INTO catalog.variant_prices (variant_id, kind, price_paise, mrp_paise, starts_at, ends_at)
			VALUES ($1::uuid, $2::text, $3::bigint, $4::bigint, $5::timestamptz, $6::timestamptz) RETURNING id::text`,
			v, kind, price, mrp, starts, ends).Scan(&id); err != nil {
			t.Fatalf("add a %s price: %v", kind, err)
		}
		return id
	}
	now := time.Now().UTC().Truncate(time.Microsecond)

	want("no price rows", 149900, 199900, nil)
	insert("regular", 139900, 199900, now.Add(-time.Hour), nil)
	want("a regular price below the MRP is no offer", 139900, 199900, nil)

	end := now.Add(time.Hour)
	sale := insert("sale", 99900, 199900, now.Add(-time.Minute), &end)
	want("a live sale", 99900, 199900, &end)
	insert("sale", 89900, 199900, now.Add(30*time.Minute), &end)
	want("a later sale has not started", 99900, 199900, &end)

	// The sale ends now; the live columns are untouched, as when the tick has not run yet.
	if _, err := mc.Exec(ctx, `UPDATE catalog.variant_prices SET ends_at = now() - interval '1 second' WHERE id = $1::uuid`, sale); err != nil {
		t.Fatalf("end the sale: %v", err)
	}
	want("the sale has ended", 139900, 199900, nil)

	late := now.Add(2 * time.Hour)
	cancelled := insert("sale", 79900, 199900, now.Add(-time.Minute), &late)
	if _, err := mc.Exec(ctx, `UPDATE catalog.variant_prices SET cancelled_at = now() WHERE id = $1::uuid`, cancelled); err != nil {
		t.Fatalf("cancel a sale: %v", err)
	}
	want("a cancelled sale is ignored", 139900, 199900, nil)

	// The view and Mission Control's own rule agree.
	var rule int64
	if err := mc.QueryRow(ctx, `SELECT price_paise FROM catalog.effective_price($1::uuid, now())`, v).Scan(&rule); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := read("same rule"); got != rule {
		t.Errorf("variants_v3 says %d, catalog.effective_price says %d", got, rule)
	}
	wantDenied(t, store, `SELECT count(*) FROM catalog.variant_prices`)
}

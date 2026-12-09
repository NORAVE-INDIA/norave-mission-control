package db

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// TestDiscountCodesDatabase (Phase 7, step 7a): a code is made, changed over its version, covers chosen products and
// sizes, is switched off (and leaves the store's view at once), and is never taken twice. Only with NORAVE_DB_TESTS=1.
func TestDiscountCodesDatabase(t *testing.T) {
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
	var mailed []string // who a kept code was emailed to, by a stand in for the real sender
	svc.WithCodeMailer(func(_ context.Context, to string, vals map[string]string) error {
		mailed = append(mailed, to+" "+vals["code"])
		return nil
	})
	owner := catalog.Actor{Name: "Test owner", Role: "owner"}
	code := "TEST-" + strings.ToUpper(randHex(4))

	in := catalog.DiscountInput{Code: strings.ToLower(code), Kind: "percent", Value: 15, AppliesTo: "all", MaxPerPerson: 1, MinOrderRupees: 1000}
	c, err := svc.SaveDiscountCode(ctx, owner, "", in)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = mig.Exec(context.Background(), `DELETE FROM catalog.discount_codes WHERE id = $1::uuid`, c.ID)
	})
	if c.Code != code || c.Value != 15 || c.MinOrderRupees != 1000 || !c.Active || c.Version != 1 {
		t.Fatalf("saved = %+v", c)
	}
	var bp, minPaise int64
	if err := mc.QueryRow(ctx, `SELECT value, min_order_paise FROM catalog_public.discount_codes_v1 WHERE id = $1::uuid`, c.ID).Scan(&bp, &minPaise); err != nil || bp != 1500 || minPaise != 100000 {
		t.Errorf("the store sees %d basis points and %d paise, %v", bp, minPaise, err)
	}
	if _, err := svc.SaveDiscountCode(ctx, catalog.Actor{Name: "Test editor", Role: "editor"}, "", in); err == nil {
		t.Error("an editor made a code")
	}
	if _, err := svc.SaveDiscountCode(ctx, owner, "", in); err == nil {
		t.Error("a second code took the same text")
	}

	// Chosen: a whole product and one size of another; a size of the wrong product is refused.
	whole := fx.product(t, mc, "active", false)
	other := fx.product(t, mc, "active", false)
	size := fx.variant(t, other, "active", 3)
	in.AppliesTo, in.Version = "chosen", c.Version
	in.Targets = []catalog.CodeTarget{{ProductID: whole}, {ProductID: other, VariantID: size}}
	c, err = svc.SaveDiscountCode(ctx, owner, c.ID, in)
	if err != nil || c.Version != 2 || len(c.Targets) != 2 || c.Targets[0].ProductName == "" {
		t.Fatalf("chosen = %+v, %v", c, err)
	}
	var seen int
	if err := mc.QueryRow(ctx, `SELECT count(*) FROM catalog_public.discount_code_targets_v1 WHERE code_id = $1::uuid`, c.ID).Scan(&seen); err != nil || seen != 2 {
		t.Errorf("the store sees %d of what the code covers, %v", seen, err)
	}
	wrong := in
	wrong.Version = c.Version
	wrong.Targets = []catalog.CodeTarget{{ProductID: whole, VariantID: size}}
	if _, err := svc.SaveDiscountCode(ctx, owner, c.ID, wrong); err == nil || !strings.Contains(err.Error(), "check the highlighted") {
		t.Errorf("a size of another product = %v", err)
	}
	// Someone else saved first: refused, nothing changed.
	in.Version = 1
	if _, err := svc.SaveDiscountCode(ctx, owner, c.ID, in); err == nil || !strings.Contains(err.Error(), "Someone else changed this") {
		t.Errorf("a stale save = %v", err)
	}

	// The size picker: found by name, every size of a product together, an archived product never, "%" taken as a letter.
	word := "Zorvex" + strings.ToUpper(randHex(3))
	for id, name := range map[string]string{whole: word + " Belt", other: word + " Boot"} {
		if _, err := mc.Exec(ctx, `UPDATE catalog.products SET name = $2 WHERE id = $1`, id, name); err != nil {
			t.Fatal(err)
		}
	}
	gone := fx.product(t, mc, "archived", false)
	fx.variant(t, gone, "active", 1)
	if _, err := mc.Exec(ctx, `UPDATE catalog.products SET name = $2 WHERE id = $1`, gone, word+" Old"); err != nil {
		t.Fatal(err)
	}
	found, err := svc.DiscountPickable(ctx, strings.ToLower(word))
	if err != nil {
		t.Fatal(err)
	}
	products := map[string]int{}
	for _, f := range found {
		products[f.ProductID]++
	}
	if products[gone] != 0 || products[other] != 1 {
		t.Errorf("picker found %v (archived %s, the boot %s with one size)", products, gone, other)
	}
	if none, err := svc.DiscountPickable(ctx, word+"%"); err != nil || len(none) != 0 {
		t.Errorf("a %% in the search matched %d sizes, %v", len(none), err)
	}

	// Up to 100 percent off (owner, 9 Dec 2026): the database takes it too.
	in.Value, in.Version, in.AppliesTo, in.Targets = 100, c.Version, "all", nil
	if c, err = svc.SaveDiscountCode(ctx, owner, c.ID, in); err != nil || c.Value != 100 {
		t.Fatalf("100 percent = %+v, %v", c, err)
	}

	// Kept for one shopper with an account (owner, 9 Dec 2026): found by email, saved, seen by the store, named only to
	// roles that see People; a shopper who is not in People is refused.
	var shopper, email string
	if err := mc.QueryRow(ctx, `SELECT id::text, email::text FROM commerce.customers WHERE anonymised_at IS NULL AND signed_up_at IS NOT NULL
		ORDER BY signed_up_at DESC LIMIT 1`).Scan(&shopper, &email); err == nil {
		people, err := svc.DiscountShoppers(ctx, owner, strings.ToUpper(email))
		if err != nil || len(people) == 0 || people[0].ID != shopper {
			t.Fatalf("shoppers by email = %+v, %v", people, err)
		}
		if _, err := svc.DiscountShoppers(ctx, catalog.Actor{Name: "Test editor", Role: "editor"}, email); err == nil {
			t.Error("an editor looked up shoppers")
		}
		in.Version, in.ForCustomerID = c.Version, &shopper
		if c, err = svc.SaveDiscountCode(ctx, owner, c.ID, in); err != nil || c.ForPerson == nil || c.ForPerson.Email != email {
			t.Fatalf("kept for one = %+v, %v", c, err)
		}
		// They hear of it once, by email; the screen gets the address masked.
		if len(mailed) != 1 || mailed[0] != email+" "+code || c.EmailedTo == "" || c.EmailedTo == email {
			t.Errorf("kept code email: sent %v, screen says %q", mailed, c.EmailedTo)
		}
		var told int
		if err := mc.QueryRow(ctx, `SELECT count(*)::int FROM admin.audit_log WHERE action = 'discount_code.emailed' AND entity_id = $1`, c.ID).Scan(&told); err != nil || told != 1 {
			t.Errorf("the email is in the audit log %d times, %v", told, err)
		}
		var kept string
		if err := mc.QueryRow(ctx, `SELECT for_customer_id::text FROM catalog_public.discount_codes_v1 WHERE id = $1::uuid`, c.ID).Scan(&kept); err != nil || kept != shopper {
			t.Errorf("the store sees it kept for %q, %v", kept, err)
		}
		if seen, err := svc.GetDiscountCode(ctx, "viewer", c.ID); err != nil || seen.ForPerson == nil || !seen.ForPerson.Hidden || seen.ForPerson.Email != "" {
			t.Errorf("a viewer sees %+v, %v", seen.ForPerson, err)
		}
		missing := "00000000-0000-4000-8000-000000000000"
		in.Version, in.ForCustomerID = c.Version, &missing
		if _, err := svc.SaveDiscountCode(ctx, owner, c.ID, in); err == nil || !strings.Contains(err.Error(), "check the highlighted") {
			t.Errorf("a shopper not in People = %v", err)
		}
		// An edit that leaves the field out (an older screen, an app) keeps the shopper; "" gives the code to everyone.
		in.Version, in.ForCustomerID = c.Version, nil
		if c, err = svc.SaveDiscountCode(ctx, owner, c.ID, in); err != nil || c.ForPerson == nil || c.ForPerson.ID != shopper {
			t.Fatalf("an edit without the field = %+v, %v", c, err)
		}
		if len(mailed) != 1 || c.EmailedTo != "" {
			t.Errorf("an edit of a code already kept for them emailed again: %v", mailed)
		}
		everyone := ""
		in.Version, in.ForCustomerID = c.Version, &everyone
		if c, err = svc.SaveDiscountCode(ctx, owner, c.ID, in); err != nil || c.ForPerson != nil {
			t.Fatalf("back to everyone = %+v, %v", c, err)
		}
		// A campaign carries the code to many people, so it cannot then be kept for one.
		var campaign string
		if err := mig.QueryRow(ctx, `INSERT INTO content.campaigns (title, offer, code, starts_on, ends_on, discount_id, created_by_name, updated_by_name)
		  VALUES ('test-kept', '', $1, '2020-01-01', '2020-01-31', $2::uuid, 'Test', 'Test') RETURNING id::text`, strings.ToLower(code), c.ID).Scan(&campaign); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = mig.Exec(context.Background(), `DELETE FROM content.campaigns WHERE id = $1::uuid`, campaign)
		})
		in.Version, in.ForCustomerID = c.Version, &shopper
		if _, err := svc.SaveDiscountCode(ctx, owner, c.ID, in); err == nil || !strings.Contains(err.Error(), "check the highlighted") {
			t.Errorf("a code on a campaign kept for one = %v", err)
		}
		in.ForCustomerID = nil
	} else {
		t.Log("no shopper with an account on the dev branch, so keeping a code for one is not tried")
	}

	// Switched off: gone from the store at once, its targets too; a second tap writes nothing.
	if c, err = svc.SetDiscountCodeActive(ctx, owner, c.ID, false); err != nil || c.Active {
		t.Fatalf("switch off = %+v, %v", c, err)
	}
	if err := mc.QueryRow(ctx, `SELECT count(*) FROM catalog_public.discount_codes_v1 WHERE id = $1::uuid`, c.ID).Scan(&seen); err != nil || seen != 0 {
		t.Errorf("a code switched off is still on the store: %d, %v", seen, err)
	}
	if err := mc.QueryRow(ctx, `SELECT count(*) FROM catalog_public.discount_code_targets_v1 WHERE code_id = $1::uuid`, c.ID).Scan(&seen); err != nil || seen != 0 {
		t.Errorf("a switched off code's products are still on the store: %d, %v", seen, err)
	}
	again, err := svc.SetDiscountCodeActive(ctx, owner, c.ID, false)
	if err != nil || again.Version != c.Version {
		t.Errorf("a second tap changed the code: %+v, %v", again, err)
	}
	if _, err := svc.SetDiscountCodeActive(ctx, catalog.Actor{Name: "Test viewer", Role: "viewer"}, c.ID, true); err == nil {
		t.Error("a viewer switched a code on")
	}
}

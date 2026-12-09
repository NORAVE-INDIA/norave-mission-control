package db

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/search"
)

// TestSearchDatabase runs the search bar's queries on the dev database: a misspelt name still finds its product, a
// SKU finds the size nested under its product, and a product in the trash is never found. Only with NORAVE_DB_TESTS=1.
func TestSearchDatabase(t *testing.T) {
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
	svc := search.NewService(pool)

	word := "Zephyrine" + strings.ToUpper(randHex(2))
	named := func(name string, deleted bool) string {
		id := fx.product(t, mc, "active", deleted)
		if _, err := mc.Exec(ctx, `UPDATE catalog.products SET name = $2 WHERE id = $1`, id, name); err != nil {
			t.Fatal(err)
		}
		return id
	}
	live := named(word+" Saddle Bag", false)
	trashed := named(word+" Old Saddle Bag", true)
	vid := fx.variant(t, live, "active", 3)
	var sku string
	if err := mc.QueryRow(ctx, `SELECT sku FROM catalog.variants WHERE id = $1`, vid).Scan(&sku); err != nil {
		t.Fatal(err)
	}

	find := func(q string) []search.Hit {
		for _, g := range svc.Find(ctx, "owner", q).Groups {
			if g.Kind == "products" {
				return g.Hits
			}
		}
		return nil
	}
	has := func(hits []search.Hit, id string) *search.Hit {
		for i := range hits {
			if hits[i].ID == id {
				return &hits[i]
			}
		}
		return nil
	}

	misspelt := strings.ToLower(word[:len(word)-3]) + word[len(word)-2:] + " sadle"
	if has(find(misspelt), live) == nil {
		t.Errorf("a misspelt name (%q) did not find its product", misspelt)
	}
	if has(find(word), trashed) != nil {
		t.Error("a product in the trash was found")
	}
	h := has(find(strings.ToLower(sku)), live)
	if h == nil || len(h.Children) != 1 || h.Children[0].ID != vid || !strings.Contains(h.Children[0].Href, "#variants") {
		t.Errorf("a SKU did not find its size under its product: %+v", h)
	}
	if got := svc.Find(ctx, "owner", "%_").Groups; len(got) != 0 {
		t.Errorf("LIKE wildcards were not escaped: %+v", got)
	}

	// Invoices (Phase 3, step 3c1): by reference and by a misspelt buyer, never for a role without invoices.view.
	var inv string
	if err := mc.QueryRow(ctx, `INSERT INTO finance.invoices (created_by_name, updated_by_name, buyer_name, reference)
	  VALUES ('Test', 'Test', $1, $2) RETURNING id::text`, word+" Traders", "REF-"+word).Scan(&inv); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = mc.Exec(context.Background(), `DELETE FROM finance.invoices WHERE id = $1::uuid`, inv) })
	invoices := func(role, q string) []search.Hit {
		for _, g := range svc.Find(ctx, role, q).Groups {
			if g.Kind == "invoices" {
				return g.Hits
			}
		}
		return nil
	}
	if h := has(invoices("owner", "ref-"+strings.ToLower(word)), inv); h == nil || h.Href != "/invoices/"+inv || h.Title != "Draft invoice" {
		t.Errorf("an invoice was not found by its reference: %+v", h)
	}
	if has(invoices("owner", misspelt[:len(misspelt)-6]+" tradrs"), inv) == nil {
		t.Error("a misspelt buyer did not find the invoice")
	}
	if has(invoices("editor", "REF-"+word), inv) != nil {
		t.Error("an editor (no invoices.view) found an invoice")
	}
	// A discarded draft is gone from search.
	if _, err := mc.Exec(ctx, `UPDATE finance.invoices SET status = 'discarded' WHERE id = $1::uuid`, inv); err != nil {
		t.Fatal(err)
	}
	if has(invoices("owner", "REF-"+word), inv) != nil {
		t.Error("a discarded invoice was found")
	}
	// A scanned number finds its invoice first. Any issued invoice will do: issuing one here would take a real number.
	var number string
	if err := mc.QueryRow(ctx, `SELECT number FROM finance.invoices WHERE status = 'issued' ORDER BY created_at DESC LIMIT 1`).Scan(&number); err == nil {
		if hits := invoices("owner", number); len(hits) == 0 || hits[0].Title != number {
			t.Errorf("scanning %s did not put its invoice first: %+v", number, hits)
		}
	}

	// Redeem codes and creators (Phase 7e): a code by its text, a creator by a misspelt name, for every role.
	codeText := "TEST-" + strings.ToUpper(word)
	creator := "Testcreator " + word
	var codeID string
	if err := mc.QueryRow(ctx, `INSERT INTO catalog.discount_codes (code, kind, value, creator, created_by_name, updated_by_name)
	  VALUES ($1, 'percent', 1000, $2, 'Test', 'Test') RETURNING id::text`, codeText, creator).Scan(&codeID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = mig.Exec(context.Background(), `DELETE FROM catalog.discount_codes WHERE id = $1::uuid`, codeID)
	})
	foundCode, foundCreator := false, false
	for _, g := range svc.Find(ctx, "viewer", strings.ToLower(codeText)).Groups {
		if h := has(g.Hits, codeID); g.Kind == "codes" && h != nil && h.Href == "/discounts?code="+codeID && strings.HasPrefix(h.Subtitle, "10% off") {
			foundCode = true
		}
	}
	for _, g := range svc.Find(ctx, "viewer", "testcreatr "+word).Groups {
		for _, h := range g.Hits {
			if g.Kind == "creators" && h.Title == creator && h.Subtitle == "1 code" {
				foundCreator = true
			}
		}
	}
	if !foundCode || !foundCreator {
		t.Errorf("code found %v, creator found by a misspelt name %v", foundCode, foundCreator)
	}

	// Expenses (Phase 9b): a misspelt vendor still finds a recorded expense, a deleted one is never found, and a role
	// without expenses (a viewer who is not a partner) finds neither. Rows go in together, as shares must add up.
	vendor := "Testvendor " + word
	var expID, goneID string
	if err := mig.QueryRow(ctx, `WITH p AS (
	    INSERT INTO finance.partners (name, share_bp, active, position, updated_by_name) VALUES ('Test Person', 0, false, 99, 'Test') RETURNING id),
	  c AS (SELECT id FROM finance.expense_categories ORDER BY position LIMIT 1),
	  e AS (INSERT INTO finance.expenses (expense_date, vendor_name, category_id, payment_mode, paid_by, total_paise, input_credit,
	      split_mode, partner_revision, created_by_name, updated_by_name)
	    SELECT current_date, $1, c.id, 'upi', 'company', 1000, 'eligible', 'shares', 0, 'Test', 'Test' FROM c RETURNING id),
	  s AS (INSERT INTO finance.expense_shares (expense_id, partner_id, position, weight, amount_paise) SELECT e.id, p.id, 0, 1, 1000 FROM e, p),
	  g AS (INSERT INTO finance.expenses (status, expense_date, vendor_name, category_id, payment_mode, paid_by, total_paise, input_credit,
	      split_mode, partner_revision, created_by_name, updated_by_name, deleted_by_name, deleted_at, delete_reason)
	    SELECT 'deleted', current_date, $1 || ' Gone', c.id, 'upi', 'company', 1000, 'eligible', 'shares', 0, 'Test', 'Test', 'Test', now(), 'test' FROM c
	    RETURNING id)
	  SELECT (SELECT id::text FROM e), (SELECT id::text FROM g)`, vendor).Scan(&expID, &goneID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = mig.Exec(bg, `WITH s AS (DELETE FROM finance.expense_shares WHERE expense_id = $1::uuid RETURNING partner_id),
		  e AS (DELETE FROM finance.expenses WHERE id IN ($1::uuid, $2::uuid))
		  DELETE FROM finance.partners WHERE id IN (SELECT partner_id FROM s)`, expID, goneID)
	})
	expenseHits := func(role, q string) []search.Hit {
		for _, g := range svc.Find(ctx, role, q).Groups {
			if g.Kind == "expenses" {
				return g.Hits
			}
		}
		return nil
	}
	byVendor := expenseHits("owner", "testvendr "+strings.ToLower(word))
	if h := has(byVendor, expID); h == nil || h.Href != "/expenses?expense="+expID {
		t.Errorf("an expense by a misspelt vendor: %+v", byVendor)
	}
	if has(byVendor, goneID) != nil {
		t.Error("a deleted expense was found")
	}
	if hits := expenseHits("viewer", vendor); len(hits) > 0 {
		t.Errorf("a viewer who is not a partner found expenses: %+v", hits)
	}

	// Campaigns (Phase 15h): a misspelt title and a part of the code find it with its state and days, opening its page;
	// finance (no campaigns.view) finds nothing.
	var campaign string
	if err := mc.QueryRow(ctx, `INSERT INTO content.campaigns (title, offer, code, starts_on, ends_on, created_by_name, updated_by_name)
	  VALUES ($1, '', $2, '2020-01-01', '2020-01-31', 'Test', 'Test') RETURNING id::text`, word+" Saddle Week", "test-"+strings.ToLower(word)).Scan(&campaign); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = mig.Exec(context.Background(), `DELETE FROM content.campaigns WHERE id = $1::uuid`, campaign)
	})
	campaignHits := func(role, q string) []search.Hit {
		for _, g := range svc.Find(ctx, role, q).Groups {
			if g.Kind == "campaigns" {
				return g.Hits
			}
		}
		return nil
	}
	want := "Ended · 1 Jan 2020 to 31 Jan 2020 · test-" + strings.ToLower(word)
	for _, q := range []string{misspelt[:len(misspelt)-6] + " sadle wek", "test-" + strings.ToLower(word)} {
		if h := has(campaignHits("owner", q), campaign); h == nil || h.Href != "/campaigns/"+campaign || h.Subtitle != want {
			t.Errorf("campaign by %q: %+v", q, h)
		}
	}
	if hits := campaignHits("finance", "test-"+strings.ToLower(word)); len(hits) > 0 {
		t.Errorf("finance found campaigns: %+v", hits)
	}

	// Size charts (Phase 4, step 4a): by name, opening the Size charts screen, for every role that sees the catalog.
	var chart string
	if err := mc.QueryRow(ctx, `INSERT INTO catalog.size_charts (name, kind, columns, created_by_name, updated_by_name)
	  VALUES ($1, 'hats', '["Size"]', 'Test', 'Test') RETURNING id::text`, "test-chart "+word).Scan(&chart); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = mig.Exec(context.Background(), `DELETE FROM catalog.size_charts WHERE id = $1::uuid`, chart)
	})
	for _, g := range svc.Find(ctx, "viewer", "chart "+strings.ToLower(word)).Groups {
		if g.Kind == "size_charts" {
			if h := has(g.Hits, chart); h != nil && h.Href == "/size-charts" && h.Subtitle == "Not linked to a product yet" {
				return
			}
		}
	}
	t.Error("a size chart was not found by its name")
}

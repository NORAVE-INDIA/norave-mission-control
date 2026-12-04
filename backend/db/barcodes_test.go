package db

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// TestBarcodesDatabase checks barcodes (S17a, migration 00054) on the shared Neon dev branch: the SQL check digit
// agrees with Go, a code is locked once saved, one size never gets two, fifty in-house codes made at once are all
// different, and a role without the right is refused. It runs only with NORAVE_DB_TESTS=1, on test- products only.
func TestBarcodesDatabase(t *testing.T) {
	if os.Getenv("NORAVE_DB_TESTS") != "1" {
		t.Skip("set NORAVE_DB_TESTS=1 to run the database tests (they use the shared Neon dev branch)")
	}
	_ = godotenv.Load("../.env")
	ctx := context.Background()
	mc := connect(t, "DATABASE_URL", "mc_api")
	mig := connect(t, "MIGRATION_DATABASE_URL", "mc_migrator")
	fx := &fixtures{mig: mig}
	t.Cleanup(func() { fx.cleanup(t, mig) })
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	// The same query mode as the app's own pool, so an audit row with no before is written as the app writes it.
	cfg.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	svc := catalog.NewService(pool, "", nil)
	owner := catalog.Actor{Name: "Test owner", Role: "owner"}

	t.Run("sql_check_digit_agrees_with_go", func(t *testing.T) {
		raw, err := os.ReadFile("../internal/catalog/testdata/barcodes.json")
		if err != nil {
			t.Fatal(err)
		}
		var vectors []struct{ In, Code string }
		if err := json.Unmarshal(raw, &vectors); err != nil {
			t.Fatal(err)
		}
		checked := 0
		for _, v := range vectors {
			if len(v.In) != 13 || strings.ContainsAny(v.In, " -") {
				continue // the SQL rule takes clean 13 digit text only; the rest is Go's to clean
			}
			var ok bool
			if err := mc.QueryRow(ctx, "SELECT catalog.ean13_ok($1)", v.In).Scan(&ok); err != nil {
				t.Fatal(err)
			}
			if ok != (v.Code == v.In) {
				t.Errorf("ean13_ok(%q) = %v, Go says %q", v.In, ok, v.Code)
			}
			checked++
		}
		if checked < 500 {
			t.Fatalf("only %d vectors checked", checked)
		}
	})

	product := fx.product(t, mc, "draft", false)
	sizeA := fx.variant(t, product, "active", 0)
	sizeB := fx.variant(t, product, "active", 0)

	t.Run("give_then_locked", func(t *testing.T) {
		b, err := svc.GiveBarcode(ctx, owner, sizeA, catalog.BarcodeInput{Code: "400 6381 333931"})
		if err != nil || b.Code != "4006381333931" || b.Kind != catalog.BarcodeGS1 {
			t.Fatalf("give: %+v, %v", b, err)
		}
		_, err = svc.GiveBarcode(ctx, owner, sizeB, catalog.BarcodeInput{Code: "4006381333931"})
		wantProblem(t, err, http.StatusUnprocessableEntity, "BARCODE_TAKEN")
		_, err = svc.GiveBarcode(ctx, owner, sizeA, catalog.BarcodeInput{InHouse: true})
		wantProblem(t, err, http.StatusConflict, "HAS_BARCODE")
		wantCode(t, execErr(ctx, mig, "UPDATE catalog.barcodes SET code = '0036000291452' WHERE variant_id = $1::uuid", sizeA), "NR030")
		wantCode(t, execErr(ctx, mig, "UPDATE catalog.barcodes SET status = 'retired', retired_at = now(), retired_reason = 'x' WHERE variant_id = $1::uuid", sizeA), "NR030")
		wantCode(t, execErr(ctx, mc, "INSERT INTO catalog.barcodes (variant_id, code, kind, set_by_label) VALUES ($1::uuid, '4006381333932', 'gs1', 'x')", sizeB), "23514")
		got, err := svc.LookupBarcode(ctx, "4006381333931")
		if err != nil || got.VariantID != sizeA || got.Status != "active" {
			t.Fatalf("lookup: %+v, %v", got, err)
		}
	})

	t.Run("never_deleted_by_the_app", func(t *testing.T) {
		wantCode(t, execErr(ctx, mc, "DELETE FROM catalog.barcodes WHERE variant_id = $1::uuid", sizeA), "42501")
		// Even the owner of the table may not, without the test clean up's switch.
		wantCode(t, execErr(ctx, mig, "DELETE FROM catalog.barcodes WHERE variant_id = $1::uuid", sizeA), "NR030")
	})

	t.Run("inhouse_skips_a_number_typed_by_hand", func(t *testing.T) {
		var next int64
		if err := mc.QueryRow(ctx, "SELECT last_value + 1 FROM catalog.inhouse_barcode_seq").Scan(&next); err != nil {
			t.Fatal(err)
		}
		taken, err := catalog.InHouseBarcode(next)
		if err != nil {
			t.Fatal(err)
		}
		p := fx.product(t, mc, "draft", false)
		typed, made := fx.variant(t, p, "active", 0), fx.variant(t, p, "active", 0)
		if _, err := svc.GiveBarcode(ctx, owner, typed, catalog.BarcodeInput{Code: taken}); err != nil {
			t.Fatal(err)
		}
		b, err := svc.GiveBarcode(ctx, owner, made, catalog.BarcodeInput{InHouse: true})
		if err != nil || b.Code == taken || b.Kind != catalog.BarcodeInHouse {
			t.Fatalf("in-house after a typed clash: %+v, %v", b, err)
		}
	})

	t.Run("archived_product_refused", func(t *testing.T) {
		p := fx.product(t, mc, "archived", false)
		v := fx.variant(t, p, "active", 0)
		_, err := svc.GiveBarcode(ctx, owner, v, catalog.BarcodeInput{InHouse: true})
		wantProblem(t, err, http.StatusConflict, "PRODUCT_ARCHIVED")
		_, err = svc.GiveInHouseToMissing(ctx, owner, p)
		wantProblem(t, err, http.StatusConflict, "PRODUCT_ARCHIVED")
	})

	t.Run("roles_without_the_right_are_refused", func(t *testing.T) {
		for _, role := range []string{"finance", "viewer"} {
			_, err := svc.GiveBarcode(ctx, catalog.Actor{Name: "Test " + role, Role: role}, sizeB, catalog.BarcodeInput{InHouse: true})
			wantProblem(t, err, http.StatusForbidden, "FORBIDDEN")
		}
	})

	t.Run("two_at_once_one_wins", func(t *testing.T) {
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := range errs {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				_, errs[i] = svc.GiveBarcode(ctx, catalog.Actor{Name: "Test editor", Role: "editor"}, sizeB, catalog.BarcodeInput{InHouse: true})
			}(i)
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("exactly one should win: %v, %v", errs[0], errs[1])
		}
	})

	t.Run("fifty_inhouse_at_once_all_different", func(t *testing.T) {
		p := fx.product(t, mc, "draft", false)
		sizes := make([]string, 50)
		for i := range sizes {
			sizes[i] = fx.variant(t, p, "active", 0)
		}
		var wg sync.WaitGroup
		codes := make([]string, len(sizes))
		errs := make([]error, len(sizes))
		for i, v := range sizes {
			wg.Add(1)
			go func(i int, v string) {
				defer wg.Done()
				var b catalog.BarcodeView
				b, errs[i] = svc.GiveBarcode(ctx, catalog.Actor{Name: "Test operations", Role: "operations"}, v, catalog.BarcodeInput{InHouse: true})
				codes[i] = b.Code
			}(i, v)
		}
		wg.Wait()
		seen := map[string]bool{}
		for i, c := range codes {
			if errs[i] != nil {
				t.Fatalf("size %d: %v", i, errs[i])
			}
			if seen[c] || !strings.HasPrefix(c, "200") {
				t.Fatalf("code %q repeated or not in-house", c)
			}
			seen[c] = true
		}
	})

	t.Run("give_inhouse_to_every_size_missing_one", func(t *testing.T) {
		p := fx.product(t, mc, "draft", false)
		have := fx.variant(t, p, "active", 0)
		fx.variant(t, p, "active", 0)
		fx.variant(t, p, "active", 0)
		fx.variant(t, p, "archived", 0)
		if _, err := svc.GiveBarcode(ctx, owner, have, catalog.BarcodeInput{InHouse: true}); err != nil {
			t.Fatal(err)
		}
		n, err := svc.GiveInHouseToMissing(ctx, owner, p)
		if err != nil || n != 2 {
			t.Fatalf("want 2 given, got %d, %v", n, err)
		}
		if n, err = svc.GiveInHouseToMissing(ctx, owner, p); err != nil || n != 0 {
			t.Fatalf("a second run gives nothing: %d, %v", n, err)
		}
	})

	t.Run("scan_sizes_in_order_saves_all_or_none", func(t *testing.T) {
		// Codes no sequence reaches soon, different on every run.
		code := func() string {
			c, err := catalog.InHouseBarcode(800_000_000 + int64(rand.IntN(99_999_999)))
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		p := fx.product(t, mc, "draft", false)
		s1, s2, s3 := fx.variant(t, p, "active", 0), fx.variant(t, p, "active", 0), fx.variant(t, p, "active", 0)
		other := fx.variant(t, fx.product(t, mc, "draft", false), "active", 0)
		c1, c2, c3 := code(), code(), code()
		has := func(v string) bool {
			var n int
			if err := mc.QueryRow(ctx, "SELECT count(*)::int FROM catalog.barcodes WHERE variant_id = $1::uuid", v).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n == 1
		}

		// A code already on another size refuses the whole save, and names the size it was scanned for.
		if _, err := svc.GiveBarcode(ctx, owner, s3, catalog.BarcodeInput{Code: c3}); err != nil {
			t.Fatal(err)
		}
		_, err := svc.GiveBarcodes(ctx, owner, p, []catalog.SizeBarcode{{VariantID: s1, Code: c1}, {VariantID: s2, Code: c3}})
		wantProblem(t, err, http.StatusUnprocessableEntity, "BARCODE_TAKEN")
		if has(s1) {
			t.Fatal("a refused save keeps nothing, not even the sizes before the clash")
		}
		// The same code twice, another product's size, a size that has one, and a role without the right.
		_, err = svc.GiveBarcodes(ctx, owner, p, []catalog.SizeBarcode{{VariantID: s1, Code: c1}, {VariantID: s2, Code: c1}})
		wantProblem(t, err, http.StatusUnprocessableEntity, "BARCODE_TWICE")
		_, err = svc.GiveBarcodes(ctx, owner, p, []catalog.SizeBarcode{{VariantID: other, Code: c1}})
		wantProblem(t, err, http.StatusNotFound, "NOT_FOUND")
		_, err = svc.GiveBarcodes(ctx, owner, p, []catalog.SizeBarcode{{VariantID: s3, Code: c1}})
		wantProblem(t, err, http.StatusConflict, "HAS_BARCODE")
		_, err = svc.GiveBarcodes(ctx, catalog.Actor{Name: "Test viewer", Role: "viewer"}, p, []catalog.SizeBarcode{{VariantID: s1, Code: c1}})
		wantProblem(t, err, http.StatusForbidden, "FORBIDDEN")

		got, err := svc.GiveBarcodes(ctx, catalog.Actor{Name: "Test operations", Role: "operations"}, p,
			[]catalog.SizeBarcode{{VariantID: s1, Code: c1}, {VariantID: s2, Code: c2}})
		if err != nil || len(got) != 2 || got[0].Code != c1 || got[1].Code != c2 || !has(s1) || !has(s2) {
			t.Fatalf("save all: %+v, %v", got, err)
		}
		var audited int
		if err := mc.QueryRow(ctx, `SELECT count(*)::int FROM admin.audit_log WHERE action = 'barcode.given' AND entity_id = ANY($1::text[])`,
			[]string{s1, s2}).Scan(&audited); err != nil {
			t.Fatal(err)
		}
		if audited != 2 {
			t.Fatalf("one audit sentence per size, got %d", audited)
		}
	})
	t.Run("print_labels_writes_each_size_down", func(t *testing.T) {
		var got []catalog.SizeLabel
		printer := svc.WithLabelPrinter(func(_ context.Context, labels []catalog.SizeLabel, _ catalog.LabelLayout) ([]byte, error) {
			got = labels
			return []byte("%PDF-test"), nil
		})
		p := fx.product(t, mc, "draft", false)
		m, l := fx.variant(t, p, "active", 3), fx.variant(t, p, "active", 0)
		if _, err := svc.GiveBarcode(ctx, owner, m, catalog.BarcodeInput{InHouse: true}); err != nil {
			t.Fatal(err)
		}
		req := func(sizes ...catalog.LabelCopies) catalog.LabelRequest {
			return catalog.LabelRequest{Sheet: "a4", Sizes: sizes}
		}
		// A size with no barcode refuses the whole print, and nothing is written down.
		_, err := printer.PrintLabels(ctx, owner, p, req(catalog.LabelCopies{VariantID: m, Copies: 2}, catalog.LabelCopies{VariantID: l, Copies: 1}))
		wantProblem(t, err, http.StatusUnprocessableEntity, "NO_BARCODE")
		_, err = printer.PrintLabels(ctx, catalog.Actor{Name: "Test viewer", Role: "viewer"}, p, req(catalog.LabelCopies{VariantID: m, Copies: 1}))
		wantProblem(t, err, http.StatusForbidden, "FORBIDDEN")
		other := fx.variant(t, fx.product(t, mc, "draft", false), "active", 0)
		_, err = printer.PrintLabels(ctx, owner, p, req(catalog.LabelCopies{VariantID: other, Copies: 1}))
		wantProblem(t, err, http.StatusNotFound, "NOT_FOUND")

		out, err := printer.PrintLabels(ctx, catalog.Actor{Name: "Test operations", Role: "operations"}, p, req(catalog.LabelCopies{VariantID: m, Copies: 3}))
		if err != nil || string(out.Bytes) != "%PDF-test" || len(got) != 3 || got[0].Barcode == "" || got[0].MRPPaise != 199900 {
			t.Fatalf("print: %+v %v %+v", out, err, got)
		}
		if _, err := printer.PrintLabels(ctx, owner, p, req(catalog.LabelCopies{VariantID: m, Copies: 2})); err != nil {
			t.Fatal(err)
		}
		var printed, audited int
		if err := mc.QueryRow(ctx, "SELECT COALESCE(sum(copies), 0)::int FROM catalog.label_prints WHERE variant_id = $1::uuid", m).Scan(&printed); err != nil {
			t.Fatal(err)
		}
		if err := mc.QueryRow(ctx, "SELECT count(*)::int FROM admin.audit_log WHERE action = 'labels.printed' AND entity_id = $1", m).Scan(&audited); err != nil {
			t.Fatal(err)
		}
		if printed != 5 || audited != 2 {
			t.Fatalf("want 5 labels over 2 prints written down, got %d labels, %d audit rows", printed, audited)
		}
		// No MRP: the full label asks for it, the barcode and SKU print without it. An id in capitals is the same size.
		if _, err := fx.mig.Exec(ctx, "UPDATE catalog.variants SET mrp_paise = NULL WHERE id = $1::uuid", m); err != nil {
			t.Fatal(err)
		}
		_, err = printer.PrintLabels(ctx, owner, p, req(catalog.LabelCopies{VariantID: m, Copies: 1}))
		wantProblem(t, err, http.StatusUnprocessableEntity, "NO_MRP")
		code := req(catalog.LabelCopies{VariantID: strings.ToUpper(m), Copies: 1})
		code.Show = "code"
		if _, err := printer.PrintLabels(ctx, owner, p, code); err != nil || len(got) != 1 {
			t.Fatalf("barcode and SKU only, no MRP needed: %v %d", err, len(got))
		}
		wantCode(t, execErr(ctx, mc, "UPDATE catalog.label_prints SET copies = 1 WHERE variant_id = $1::uuid", m), "42501")
		wantCode(t, execErr(ctx, mc, "DELETE FROM catalog.label_prints WHERE variant_id = $1::uuid", m), "42501")
	})

	t.Run("stock_count_compares_then_sets_counted_sizes_once", func(t *testing.T) {
		n := func(v int) *int { return &v }
		p := fx.product(t, mc, "draft", false)
		a, b, c := fx.variant(t, p, "active", 5), fx.variant(t, p, "active", 2), fx.variant(t, p, "active", 4)
		ops := catalog.Actor{Name: "Test operations", Role: "operations"}
		items := []catalog.CountItem{{VariantID: a, Counted: n(3)}, {VariantID: b, Counted: n(2)}}
		check, err := svc.CountStock(ctx, ops, items, false, "")
		if err != nil || len(check.Rows) != 2 || check.Applied != 0 || onHand(t, mc, a) != 5 {
			t.Fatalf("a check changes nothing: %+v %v", check, err)
		}
		for _, r := range check.Rows {
			if r.VariantID == a && r.Change != -2 {
				t.Errorf("a: change %d, want -2", r.Change)
			}
		}
		// The size with stock that was not scanned is offered, to count as none.
		if len(check.NotScanned) != 1 || check.NotScanned[0].VariantID != c || check.NotScanned[0].OnHand != 4 {
			t.Errorf("not scanned = %+v", check.NotScanned)
		}
		_, err = svc.CountStock(ctx, catalog.Actor{Name: "Test viewer", Role: "viewer"}, items, true, randUUID())
		wantProblem(t, err, http.StatusForbidden, "FORBIDDEN")
		// Stock that moved since the comparison is never overwritten blind.
		_, err = svc.CountStock(ctx, ops, []catalog.CountItem{{VariantID: a, Counted: n(3), OnHand: n(9)}}, true, randUUID())
		wantProblem(t, err, http.StatusConflict, "STOCK_MOVED")
		key := randUUID()
		done, err := svc.CountStock(ctx, ops, append(items, catalog.CountItem{VariantID: c, Counted: n(0), OnHand: n(4)}), true, key)
		if err != nil || done.Applied != 2 || onHand(t, mc, a) != 3 || onHand(t, mc, b) != 2 || onHand(t, mc, c) != 0 {
			t.Fatalf("apply: %+v %v, now %d %d %d", done, err, onHand(t, mc, a), onHand(t, mc, b), onHand(t, mc, c))
		}
		// The same save sent again (a retry after a lost answer, with the stock the comparison showed, as the screen
		// sends it) changes nothing twice and is not refused as moved stock.
		shown := []catalog.CountItem{{VariantID: a, Counted: n(3), OnHand: n(5)}, {VariantID: b, Counted: n(2), OnHand: n(2)}, {VariantID: c, Counted: n(0), OnHand: n(4)}}
		if again, err := svc.CountStock(ctx, ops, shown, true, key); err != nil || again.Applied != 0 || onHand(t, mc, a) != 3 {
			t.Fatalf("a retried count changed again: %+v %v, now %d", again, err, onHand(t, mc, a))
		}
		// The same count with a changed number is refused, never guessed.
		_, err = svc.CountStock(ctx, ops, []catalog.CountItem{{VariantID: a, Counted: n(4)}}, true, key)
		wantProblem(t, err, http.StatusConflict, "COUNT_CHANGED")
		// An archived size is not counted.
		gone := fx.variant(t, p, "archived", 1)
		_, err = svc.CountStock(ctx, ops, []catalog.CountItem{{VariantID: gone, Counted: n(0)}}, false, "")
		wantProblem(t, err, http.StatusConflict, "VARIANT_ARCHIVED")
	})

	t.Run("stock_in_adds_every_size_or_none", func(t *testing.T) {
		p := fx.product(t, mc, "draft", false)
		a, b := fx.variant(t, p, "active", 2), fx.variant(t, p, "active", 0)
		ops := catalog.Actor{Name: "Test operations", Role: "operations"}
		key := randUUID()
		items := []catalog.ReceiveItem{{VariantID: a, Quantity: 3}, {VariantID: strings.ToUpper(b), Quantity: 1}}
		// A size that is not there refuses the whole save: nothing is added to the others.
		_, err := svc.ReceiveStock(ctx, ops, append(items, catalog.ReceiveItem{VariantID: randUUID(), Quantity: 1}), randUUID())
		wantProblem(t, err, http.StatusNotFound, "NOT_FOUND")
		if onHand(t, mc, a) != 2 {
			t.Fatal("a refused stock in changes nothing")
		}
		_, err = svc.ReceiveStock(ctx, catalog.Actor{Name: "Test viewer", Role: "viewer"}, items, key)
		wantProblem(t, err, http.StatusForbidden, "FORBIDDEN")
		out, err := svc.ReceiveStock(ctx, ops, items, key)
		if err != nil || out.Pieces != 4 || onHand(t, mc, a) != 5 || onHand(t, mc, b) != 1 {
			t.Fatalf("stock in: %+v %v, now %d and %d", out, err, onHand(t, mc, a), onHand(t, mc, b))
		}
		// The same save sent again (a retry) adds nothing twice.
		if _, err := svc.ReceiveStock(ctx, ops, items, key); err != nil || onHand(t, mc, a) != 5 || onHand(t, mc, b) != 1 {
			t.Fatalf("a retried stock in added again: %v, now %d and %d", err, onHand(t, mc, a), onHand(t, mc, b))
		}
		// The same count with a changed number (its answer was lost, then one more scanned) is refused, never guessed.
		_, err = svc.ReceiveStock(ctx, ops, []catalog.ReceiveItem{{VariantID: a, Quantity: 4}, {VariantID: b, Quantity: 1}}, key)
		wantProblem(t, err, http.StatusConflict, "COUNT_CHANGED")
		if onHand(t, mc, a) != 5 {
			t.Fatal("a refused changed count adds nothing")
		}
		// An archived size takes no stock in.
		gone := fx.variant(t, p, "archived", 0)
		_, err = svc.ReceiveStock(ctx, ops, []catalog.ReceiveItem{{VariantID: gone, Quantity: 1}}, randUUID())
		wantProblem(t, err, http.StatusConflict, "VARIANT_ARCHIVED")
	})
}

func execErr(ctx context.Context, c *pgx.Conn, sql string, args ...any) error {
	_, err := c.Exec(ctx, sql, args...)
	return err
}

func wantProblem(t *testing.T, err error, status int, code string) {
	t.Helper()
	var p *httpapi.Problem
	if !errors.As(err, &p) || p.Status != status || p.Code != code {
		t.Errorf("want %d %s, got %v", status, code, err)
	}

}

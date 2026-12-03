package db

import (
	"context"
	"crypto/rand"
	"math/big"
	"net/http"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// gs1Code makes a valid EAN-13 starting with 4, so it is filed as GS1 and is new to the table.
func gs1Code(t *testing.T) string {
	t.Helper()
	first := "4"
	for len(first) < 12 {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			t.Fatal(err)
		}
		first += n.String()
	}
	return first + string(catalog.CheckDigit(first))
}

// TestBarcodesPageDatabase runs the Barcodes page on the dev database: a GS1 sheet is checked line by line and saved
// only when every line is good; a code is replaced or retired only by an owner or admin with the right last 4 digits,
// the old code then scans as replaced and is never given again. Only with NORAVE_DB_TESTS=1, on test- products only.
func TestBarcodesPageDatabase(t *testing.T) {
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
	editor := catalog.Actor{Name: "Test editor", Role: "editor"}

	product := fx.product(t, mc, "draft", false)
	a, b := fx.variant(t, product, "active", 0), fx.variant(t, product, "active", 0)
	sku := func(id string) string {
		var s string
		if err := mc.QueryRow(ctx, "SELECT sku FROM catalog.variants WHERE id = $1", id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	codeA, codeB := gs1Code(t), gs1Code(t)

	t.Run("a_sheet_with_one_bad_line_saves_nothing", func(t *testing.T) {
		lines := []catalog.ImportLine{{SKU: sku(a), Code: codeA}, {SKU: "NO-SUCH-SKU", Code: codeB}, {SKU: sku(b), Code: "2000000000015"}}
		got, err := svc.ImportBarcodes(ctx, owner, lines, true)
		if err != nil {
			t.Fatal(err)
		}
		if got.Saved != 0 || got.Lines[0].Problem != "" || got.Lines[1].Problem == "" || got.Lines[2].Problem == "" {
			t.Fatalf("checked lines = %+v", got)
		}
		if h, _ := svc.BarcodeHistory(ctx, a); len(h) != 0 {
			t.Fatalf("a refused sheet saved %+v", h)
		}
	})

	t.Run("a_good_sheet_saves_every_line", func(t *testing.T) {
		got, err := svc.ImportBarcodes(ctx, owner, []catalog.ImportLine{{SKU: sku(a), Code: codeA}, {SKU: sku(b), Code: codeB}}, true)
		if err != nil || got.Saved != 2 {
			t.Fatalf("import: %+v, %v", got, err)
		}
	})

	t.Run("only_owners_and_admins_change_a_code", func(t *testing.T) {
		_, err := svc.ChangeBarcode(ctx, editor, a, catalog.BarcodeChange{Reason: "printed_wrong", Last4: codeA[9:], InHouse: true})
		wantProblem(t, err, http.StatusForbidden, "FORBIDDEN")
		_, err = svc.ChangeBarcode(ctx, owner, a, catalog.BarcodeChange{Reason: "printed_wrong", Last4: "0000", InHouse: true})
		if codeA[9:] != "0000" {
			wantProblem(t, err, http.StatusUnprocessableEntity, "WRONG_DIGITS")
		}
	})

	t.Run("replace_keeps_the_old_code_as_replaced", func(t *testing.T) {
		got, err := svc.ChangeBarcode(ctx, owner, a, catalog.BarcodeChange{Reason: "moved_to_gs1", Last4: codeA[9:], InHouse: true})
		if err != nil || got.Kind != catalog.BarcodeInHouse {
			t.Fatalf("replace: %+v, %v", got, err)
		}
		old, err := svc.LookupBarcode(ctx, codeA)
		if err != nil || old.Status != "retired" || old.ReplacedBy != got.Code {
			t.Fatalf("the old code = %+v, %v; want retired and replaced by %s", old, err, got.Code)
		}
		_, err = svc.GiveBarcode(ctx, owner, b, catalog.BarcodeInput{Code: codeA})
		if err == nil {
			t.Fatal("a retired code was given again")
		}
		page, err := svc.ListBarcodes(ctx, catalog.BarcodeFilter{Tab: "replaced", Q: codeA, Page: 1, Size: 20})
		if err != nil || len(page.Items) != 1 || page.Items[0].ReplacedBy != got.Code || page.Items[0].Reason != "Moved to GS1" {
			t.Fatalf("Replaced tab = %+v, %v", page, err)
		}
	})

	t.Run("retire_leaves_the_size_without_a_code", func(t *testing.T) {
		_, err := svc.ChangeBarcode(ctx, owner, b, catalog.BarcodeChange{Reason: "other", Last4: codeB[9:], Retire: true})
		wantProblem(t, err, http.StatusUnprocessableEntity, "BAD_REASON")
		if _, err := svc.ChangeBarcode(ctx, owner, b, catalog.BarcodeChange{Reason: "other", Note: "test", Last4: codeB[9:], Retire: true}); err != nil {
			t.Fatal(err)
		}
		page, err := svc.ListBarcodes(ctx, catalog.BarcodeFilter{Tab: "none", Q: sku(b), Page: 1, Size: 20})
		if err != nil || len(page.Items) != 1 || page.Items[0].VariantID != b {
			t.Fatalf("No barcode tab = %+v, %v", page, err)
		}
		h, err := svc.BarcodeHistory(ctx, b)
		if err != nil || len(h) != 1 || h[0].Status != "retired" || h[0].Reason != "Other: test" {
			t.Fatalf("history = %+v, %v", h, err)
		}
	})

	t.Run("a_retired_code_never_changes_again", func(t *testing.T) {
		wantCode(t, execErr(ctx, mig, "WITH ok AS (SELECT set_config('norave.barcode_change', 'confirmed', false)) UPDATE catalog.barcodes SET retired_reason = 'x' WHERE code = $1 AND EXISTS (SELECT 1 FROM ok)", codeB), "NR030")
	})

	t.Run("a_code_pasted_with_spaces_is_found", func(t *testing.T) {
		grouped := codeB[:1] + " " + codeB[1:7] + " " + codeB[7:]
		page, err := svc.ListBarcodes(ctx, catalog.BarcodeFilter{Tab: "replaced", Q: grouped, Page: 1, Size: 20})
		if err != nil || len(page.Items) != 1 {
			t.Fatalf("search %q = %+v, %v", grouped, page, err)
		}
	})

	t.Run("archived_products_are_left_out_and_refused", func(t *testing.T) {
		p := fx.product(t, mc, "draft", false)
		v := fx.variant(t, p, "active", 0)
		code := gs1Code(t)
		if _, err := svc.GiveBarcode(ctx, owner, v, catalog.BarcodeInput{Code: code}); err != nil {
			t.Fatal(err)
		}
		if _, err := mc.Exec(ctx, "UPDATE catalog.products SET status = 'archived' WHERE id = $1", p); err != nil {
			t.Fatal(err)
		}
		page, err := svc.ListBarcodes(ctx, catalog.BarcodeFilter{Q: code, Page: 1, Size: 20})
		if err != nil || len(page.Items) != 0 {
			t.Fatalf("an archived product's size is listed: %+v, %v", page, err)
		}
		_, err = svc.ChangeBarcode(ctx, owner, v, catalog.BarcodeChange{Reason: "printed_wrong", Last4: code[9:], InHouse: true})
		wantProblem(t, err, http.StatusConflict, "PRODUCT_ARCHIVED")
	})
}

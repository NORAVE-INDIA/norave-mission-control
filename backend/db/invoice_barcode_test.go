package db

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// TestInvoiceLinesKeepTheirBarcode: the step that issues an invoice copies each line's size barcode onto the line
// (Phase 3). Checked on a draft that is removed afterwards. Only with NORAVE_DB_TESTS=1.
func TestInvoiceLinesKeepTheirBarcode(t *testing.T) {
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

	p := fx.product(t, mc, "draft", false)
	coded, plain := fx.variant(t, p, "active", 0), fx.variant(t, p, "active", 0)
	b, err := svc.GiveBarcode(ctx, catalog.Actor{Name: "Test owner", Role: "owner"}, coded, catalog.BarcodeInput{InHouse: true})
	if err != nil {
		t.Fatal(err)
	}
	var inv string
	if err := mc.QueryRow(ctx, `INSERT INTO finance.invoices (created_by_name, updated_by_name) VALUES ('Test', 'Test') RETURNING id::text`).Scan(&inv); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = mc.Exec(context.Background(), `DELETE FROM finance.invoice_lines WHERE invoice_id = $1::uuid`, inv)
		_, _ = mc.Exec(context.Background(), `DELETE FROM finance.invoices WHERE id = $1::uuid`, inv)
	})
	for i, v := range []string{coded, plain} {
		if _, err := mc.Exec(ctx, `INSERT INTO finance.invoice_lines (invoice_id, position, product_id, variant_id, description, hsn, quantity, unit, price_paise,
		    base_rate_bp, rate_bp, taxable_paise, cgst_paise, sgst_paise, igst_paise, total_paise)
		  VALUES ($1::uuid, $2, $3::uuid, $4::uuid, 'Test hat', '6505', 1, 'NOS', 100000, 500, 500, 95238, 2381, 2381, 0, 100000)`, inv, i, p, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := dbq.New(pool).CopyLineBarcodes(ctx, inv); err != nil {
		t.Fatal(err)
	}
	rows, err := mc.Query(ctx, `SELECT variant_id::text, barcode FROM finance.invoice_lines WHERE invoice_id = $1::uuid`, inv)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for rows.Next() {
		var v, code string
		if err := rows.Scan(&v, &code); err != nil {
			t.Fatal(err)
		}
		got[v] = code
	}
	if got[coded] != b.Code || got[plain] != "" {
		t.Errorf("lines = %v, want %s on the coded size and nothing on the other", got, b.Code)
	}
}

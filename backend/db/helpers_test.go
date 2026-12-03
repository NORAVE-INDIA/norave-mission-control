package db

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// connect opens one connection as the role named by the environment variable
// and checks it really is that role, so a mixed up URL fails loudly.
// Queries use the extended protocol without cached statements, which works
// both on a direct URL and through Neon's pooler. Every parameter in the SQL
// below carries an explicit cast for that reason.
func connect(t *testing.T, envName, wantRole string) *pgx.Conn {
	t.Helper()
	url := os.Getenv(envName)
	if url == "" {
		t.Fatalf("%s is empty, set it in backend/.env (infra/neon-bootstrap.sh dev writes it)", envName)
	}
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatalf("%s is not a valid database URL", envName)
	}
	cfg.DefaultQueryExecMode = pgx.QueryExecModeExec
	cfg.ConnectTimeout = 15 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect with %s: %v", envName, err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	var role string
	if err := conn.QueryRow(ctx, "SELECT current_user::text").Scan(&role); err != nil {
		t.Fatalf("read current role for %s: %v", envName, err)
	}
	if role != wantRole {
		t.Fatalf("%s connects as role %q, the tests expect %q", envName, role, wantRole)
	}
	return conn
}

// pgCode returns the SQLSTATE of err, or "" when it is not a Postgres error.
func pgCode(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

// wantCode fails unless err carries the given SQLSTATE.
func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected SQLSTATE %s, the statement succeeded", code)
	}
	if got := pgCode(err); got != code {
		t.Fatalf("expected SQLSTATE %s, got %q: %v", code, got, err)
	}
}

// wantDenied runs sql inside a transaction that is always rolled back and
// fails unless Postgres refuses it with 42501 (insufficient privilege).
func wantDenied(t *testing.T, conn *pgx.Conn, sql string, args ...any) {
	t.Helper()
	ctx := context.Background()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, sql, args...)
	wantCode(t, err, "42501")
}

// randHex returns n random bytes as 2n hex characters.
func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// randUUID returns a random, well formed UUID string.
func randUUID() string {
	h := randHex(16)
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}

// fixtures tracks the catalog rows a run created so they can be removed.
type fixtures struct {
	// mig is the migrator connection. The app role may not write stock, so test variants are made through it.
	mig *pgx.Conn
	// products are removed completely at the end.
	products []string
	// retired products stay, archived and soft deleted, because the store
	// owns order rows that point at their variants and no credential the
	// tests hold may delete those rows.
	retired  []string
	versions []int
	// collections and subBrands are made by the catalog editing tests and removed with the rest.
	collections []string
	subBrands   []string
}

// cleanup removes what the run created, using the migrator role that owns
// the catalog tables (the app role may not delete stock movements).
func (f *fixtures) cleanup(t *testing.T, mig *pgx.Conn) {
	t.Helper()
	ctx := context.Background()
	steps := []struct {
		sql  string
		args []any
	}{
		{`DELETE FROM catalog.collection_products WHERE collection_id = ANY($1::uuid[]) OR product_id = ANY($2::uuid[])`, []any{f.collections, f.products}},
		{`DELETE FROM catalog.collection_slug_history WHERE collection_id = ANY($1::uuid[])`, []any{f.collections}},
		{`DELETE FROM catalog.collections WHERE id = ANY($1::uuid[])`, []any{f.collections}},
		{`DELETE FROM catalog.variant_prices WHERE variant_id IN (SELECT id FROM catalog.variants WHERE product_id = ANY($1::uuid[]))`, []any{f.products}},
		{`DELETE FROM catalog.product_images WHERE product_id = ANY($1::uuid[])`, []any{f.products}},
		{`DELETE FROM catalog.product_options WHERE product_id = ANY($1::uuid[])`, []any{f.products}},
		{`DELETE FROM catalog.product_slug_history WHERE product_id = ANY($1::uuid[])`, []any{f.products}},
		{`DELETE FROM catalog.stock_movements WHERE variant_id IN (SELECT id FROM catalog.variants WHERE product_id = ANY($1::uuid[]))`, []any{f.products}},
		{`DELETE FROM catalog.stock_reservations WHERE variant_id IN (SELECT id FROM catalog.variants WHERE product_id = ANY($1::uuid[]))`, []any{f.products}},
		// Barcodes of test products (web address test-...) are the only ones the guard lets go, and only with its switch
		// on in this session.
		{`SELECT set_config('norave.barcode_cleanup', 'test-data', false)`, nil},
		{`DELETE FROM catalog.barcodes WHERE variant_id IN (SELECT id FROM catalog.variants WHERE product_id = ANY($1::uuid[]))`, []any{f.products}},
		{`DELETE FROM catalog.label_prints WHERE variant_id IN (SELECT id FROM catalog.variants WHERE product_id = ANY($1::uuid[]))`, []any{f.products}},
		{`DELETE FROM catalog.batch_pieces WHERE batch_id IN (SELECT id FROM catalog.batches WHERE product_id = ANY($1::uuid[]))`, []any{f.products}},
		{`DELETE FROM catalog.batches WHERE product_id = ANY($1::uuid[])`, []any{f.products}},
		{`DELETE FROM catalog.variants WHERE product_id = ANY($1::uuid[])`, []any{f.products}},
		{`DELETE FROM catalog.products WHERE id = ANY($1::uuid[])`, []any{f.products}},
		{`UPDATE catalog.variants SET status = 'archived' WHERE product_id = ANY($1::uuid[])`, []any{f.retired}},
		{`UPDATE catalog.products SET status = 'archived', deleted_at = now() WHERE id = ANY($1::uuid[])`, []any{f.retired}},
		{`DELETE FROM catalog.sub_brands WHERE id = ANY($1::uuid[])`, []any{f.subBrands}},
		{`DELETE FROM content.site_versions WHERE version = ANY($1::int[])`, []any{f.versions}},
	}
	for _, s := range steps {
		if _, err := mig.Exec(ctx, s.sql, s.args...); err != nil {
			t.Errorf("cleanup failed (%s): %v", strings.Fields(s.sql)[0], err)
		}
	}
}

// product creates a catalog product through the app role.
func (f *fixtures) product(t *testing.T, mc *pgx.Conn, status string, deleted bool) string {
	t.Helper()
	var id string
	err := mc.QueryRow(context.Background(),
		`INSERT INTO catalog.products (slug, name, status, deleted_at)
		 VALUES ($1::text, $2::text, $3::text, CASE WHEN $4::boolean THEN now() END) RETURNING id::text`,
		"test-"+randHex(6), "Test product "+randHex(3), status, deleted).Scan(&id)
	if err != nil {
		t.Fatalf("create test product: %v", err)
	}
	f.products = append(f.products, id)
	return id
}

// variant creates a catalog variant with stock through the migrator, because the app role cannot write stock.
// The size is random so two variants of one product never clash.
func (f *fixtures) variant(t *testing.T, productID, status string, stock int) string {
	t.Helper()
	var id string
	err := f.mig.QueryRow(context.Background(),
		`INSERT INTO catalog.variants (product_id, sku, size, price_paise, mrp_paise, stock_on_hand, status)
		 VALUES ($1::uuid, $2::text, $3::text, 149900, 199900, $4::int, $5::text) RETURNING id::text`,
		productID, "TEST-"+strings.ToUpper(randHex(6)), "S"+randHex(3), stock, status).Scan(&id)
	if err != nil {
		t.Fatalf("create test variant: %v", err)
	}
	return id
}

// onHand reads a variant's stock on hand.
func onHand(t *testing.T, mc *pgx.Conn, variantID string) int {
	t.Helper()
	var n int
	if err := mc.QueryRow(context.Background(),
		`SELECT stock_on_hand FROM catalog.variants WHERE id = $1::uuid`, variantID).Scan(&n); err != nil {
		t.Fatalf("read stock on hand: %v", err)
	}
	return n
}

// available reads a variant's available stock through the public view, as the
// store sees it.
func available(t *testing.T, store *pgx.Conn, variantID string) int {
	t.Helper()
	var n int
	if err := store.QueryRow(context.Background(),
		`SELECT available FROM catalog_public.variants_v1 WHERE id = $1::uuid`, variantID).Scan(&n); err != nil {
		t.Fatalf("read available stock: %v", err)
	}
	return n
}

// reserve calls catalog.reserve_stock and returns the reservation id.
func reserve(store *pgx.Conn, orderID, variantID string, qty int, session string) (string, error) {
	var id string
	err := store.QueryRow(context.Background(),
		`SELECT catalog.reserve_stock($1::uuid, $2::uuid, $3::int, $4::text)::text`,
		orderID, variantID, qty, session).Scan(&id)
	return id, err
}

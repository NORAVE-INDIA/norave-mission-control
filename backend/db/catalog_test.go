package db

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// TestCatalogDatabase checks the catalog editing schema (migration 00010) against the shared Neon dev branch:
// the store contract, SKUs that never repeat, column level rights on stock, the stock function, append only
// prices and the safety net that keeps a draft out of the public views. It runs only with NORAVE_DB_TESTS=1.
// Every row it makes is named test-... or TEST-... and is removed at the end through the migrator.
func TestCatalogDatabase(t *testing.T) {
	if os.Getenv("NORAVE_DB_TESTS") != "1" {
		t.Skip("set NORAVE_DB_TESTS=1 to run the database tests (they use the shared Neon dev branch)")
	}
	_ = godotenv.Load("../.env")
	mc := connect(t, "DATABASE_URL", "mc_api")
	mig := connect(t, "MIGRATION_DATABASE_URL", "mc_migrator")
	store := connect(t, "PEER_DATABASE_URL", "store_api")
	fx := &fixtures{mig: mig}
	t.Cleanup(func() { fx.cleanup(t, mig) })

	t.Run("sku_never_repeats", func(t *testing.T) { testSKUForever(t, fx, mc, mig) })
	t.Run("slugs", func(t *testing.T) { testSlugs(t, fx, mc) })
	t.Run("stock_rights", func(t *testing.T) { testStockRights(t, fx, mc) })
	t.Run("adjust_stock", func(t *testing.T) { testAdjustStock(t, fx, mc, store) })
	t.Run("adjust_stock_in_parallel", func(t *testing.T) { testAdjustParallel(t, fx) })
	t.Run("prices_are_append_only", func(t *testing.T) { testPriceHistory(t, fx, mc) })
	t.Run("store_price_ends_on_time", func(t *testing.T) { testOfferEndsOnTime(t, fx, mc, store) })
	t.Run("active_guard", func(t *testing.T) { testActiveGuard(t, fx, mc) })
	t.Run("collections_order", func(t *testing.T) { testCollectionOrder(t, fx, mc) })
	t.Run("stock_state_matches_go", func(t *testing.T) { testStockStateParity(t, mc) })
}

// TestPublicViewsUnchanged is the store contract check: the two public views and every column of catalog_public
// are exactly what they were before catalog editing, and a draft or deleted product shows in neither view.
func TestPublicViewsUnchanged(t *testing.T) {
	if os.Getenv("NORAVE_DB_TESTS") != "1" {
		t.Skip("set NORAVE_DB_TESTS=1 to run the database tests (they use the shared Neon dev branch)")
	}
	_ = godotenv.Load("../.env")
	mc := connect(t, "DATABASE_URL", "mc_api")
	mig := connect(t, "MIGRATION_DATABASE_URL", "mc_migrator")
	store := connect(t, "PEER_DATABASE_URL", "store_api")
	fx := &fixtures{mig: mig}
	t.Cleanup(func() { fx.cleanup(t, mig) })
	testPublicViewsUnchanged(t, fx, mc, store)
}

// The public views as they were before catalog editing, captured from the dev database. If a view definition or
// a column of catalog_public changes, the store contract changed, and that needs a _v2 view and the store's say.
var viewDefs = map[string]string{
	"catalog_public.products_v1": `SELECT id, slug, name, description, updated_at, sell_state FROM catalog.products p WHERE ((status = 'active'::text) AND (deleted_at IS NULL));`,
	"catalog_public.variants_v1": `SELECT v.id, v.product_id, v.sku, v.size, v.colour, v.price_paise, v.mrp_paise, v."position",
		(GREATEST((v.stock_on_hand - COALESCE(r.reserved_now, (0)::bigint)), (0)::bigint))::integer AS available
		FROM ((catalog.variants v JOIN catalog.products p ON (((p.id = v.product_id) AND (p.status = 'active'::text) AND (p.deleted_at IS NULL))))
		LEFT JOIN LATERAL ( SELECT sum(sr.quantity) AS reserved_now FROM catalog.stock_reservations sr
		WHERE ((sr.variant_id = v.id) AND (sr.status = 'active'::text) AND (sr.expires_at > now()))) r ON (true)) WHERE (v.status = 'active'::text);`,
	"content_public.site_v1": `SELECT version, payload, published_at FROM content.site_versions s WHERE (status = 'published'::text);`,
}

// In the order the check reads them (view name, then column). A view added later joins the list in its own
// migration, with the store's snapshot of these views (mc_public_v1.sql) regenerated alongside.
var publicColumns = []string{
	// 00031: the latest batch of each live product, for the store's batch block.
	"batches_v1.id uuid", "batches_v1.product_id uuid", "batches_v1.number integer", "batches_v1.pieces integer",
	"batches_v1.go_ahead integer", "batches_v1.closes_at timestamp with time zone", "batches_v1.dispatch_by date",
	"batches_v1.extended boolean", "batches_v1.held integer", "batches_v1.taking boolean",
	// 00020 to 00022: the clothing rail, with its pictures, its model and how each piece hangs.
	"clothing_rail_v1.product_id uuid", "clothing_rail_v1.position integer", "clothing_rail_v1.hang text",
	"clothing_rail_v1.front_variants jsonb", "clothing_rail_v1.front_width integer", "clothing_rail_v1.front_height integer",
	"clothing_rail_v1.back_variants jsonb", "clothing_rail_v1.side_variants jsonb", "clothing_rail_v1.model_key text",
	"clothing_rail_v1.model_credit text",
	// 00029: live collections, their live products and their covers, for the store's collection pages.
	"collection_products_v1.collection_id uuid", "collection_products_v1.product_id uuid", "collection_products_v1.position integer",
	"collections_v1.id uuid", "collections_v1.slug text", "collections_v1.name text", "collections_v1.description text",
	"collections_v1.position integer", "collections_v1.seo_title text", "collections_v1.seo_description text",
	"collections_v1.cover_asset_id uuid", "collections_v1.cover_alt text", "collections_v1.cover_width integer",
	"collections_v1.cover_height integer", "collections_v1.cover_variants jsonb",
	// The store's redeem codes (7a): live codes and what each covers.
	"discount_code_targets_v1.code_id uuid", "discount_code_targets_v1.product_id uuid", "discount_code_targets_v1.variant_id uuid",
	// 00104: a code's saving set per product.
	"discount_code_targets_v1.kind text", "discount_code_targets_v1.value integer",
	"discount_codes_v1.id uuid", "discount_codes_v1.code text", "discount_codes_v1.kind text", "discount_codes_v1.value integer",
	"discount_codes_v1.applies_to text", "discount_codes_v1.min_order_paise bigint", "discount_codes_v1.max_uses integer",
	"discount_codes_v1.max_per_person integer", "discount_codes_v1.starts_at timestamp with time zone",
	"discount_codes_v1.ends_at timestamp with time zone", "discount_codes_v1.first_order_only boolean",
	// 00101: a code made for one shopper.
	"discount_codes_v1.for_customer_id uuid",
	// 00027: the runway lookbook's looks, with their pinned pieces.
	"looks_v1.id uuid", "looks_v1.position integer", "looks_v1.title text", "looks_v1.asset_id uuid", "looks_v1.alt_text text",
	"looks_v1.width integer", "looks_v1.height integer", "looks_v1.variants jsonb", "looks_v1.pieces jsonb",
	// 00116: who each live product is for (R4).
	"product_audience_v1.id uuid", "product_audience_v1.made_for text",
	// 00118: a product's see-through picture, for the season's window.
	"product_cutouts_v1.product_id uuid", "product_cutouts_v1.variants jsonb", "product_cutouts_v1.width integer",
	"product_cutouts_v1.height integer", "product_cutouts_v1.subject_box integer[]",
	// 00060: each live product's fit note and size chart (Phase 4).
	"product_fit_v1.id uuid", "product_fit_v1.fit_note text", "product_fit_v1.chart_kind text", "product_fit_v1.chart_columns jsonb",
	"product_fit_v1.chart_rows jsonb", "product_fit_v1.chart_note text",
	// 00011: photos of live products and the low stock line, for the store.
	"product_images_v1.product_id uuid", "product_images_v1.position integer", "product_images_v1.asset_id uuid",
	"product_images_v1.alt_text text", "product_images_v1.width integer", "product_images_v1.height integer",
	"product_images_v1.variants jsonb",
	// 00029: the legal facts of live products.
	"product_legal_v1.id uuid", "product_legal_v1.country_of_origin text", "product_legal_v1.maker_kind text",
	"product_legal_v1.maker_name text", "product_legal_v1.maker_address text", "product_legal_v1.net_quantity_count integer",
	"product_legal_v1.net_quantity_unit text", "product_legal_v1.made_on date", "product_legal_v1.made_kind text",
	"product_legal_v1.care_name text", "product_legal_v1.care_phone text", "product_legal_v1.care_email text",
	// 00014: a product's own lookbook photos.
	"product_looks_v1.product_id uuid", "product_looks_v1.position integer", "product_looks_v1.asset_id uuid",
	"product_looks_v1.alt_text text", "product_looks_v1.width integer", "product_looks_v1.height integer",
	"product_looks_v1.variants jsonb", "product_looks_v1.piece_product_ids uuid[]",
	// 00114: Wear it with, the pieces picked for a product.
	"product_pairs_v1.product_id uuid", "product_pairs_v1.pair_id uuid", "product_pairs_v1.position integer",
	// 00025: a product's search title and description.
	"product_seo_v1.id uuid", "product_seo_v1.seo_title text", "product_seo_v1.seo_description text",
	// 00057: each live product's details and questions (Phase 2).
	"product_story_v1.id uuid", "product_story_v1.details jsonb", "product_story_v1.questions jsonb",
	"products_v1.id uuid", "products_v1.slug text", "products_v1.name text", "products_v1.description text",
	"products_v1.updated_at timestamp with time zone",
	// 00030: how the product is sold, added as the last column so the running store is not affected.
	"products_v1.sell_state text",
	// 00084: live share links, for the store's shared pages.
	"share_links_v1.id uuid", "share_links_v1.key_hash bytea", "share_links_v1.kind text", "share_links_v1.collection_id uuid",
	"share_links_v1.gate boolean", "share_links_v1.ends_at timestamp with time zone",
	// 00017: the trending rail's order.
	"trending_v1.product_id uuid", "trending_v1.position integer",
	"variants_v1.id uuid", "variants_v1.product_id uuid", "variants_v1.sku text", "variants_v1.size text", "variants_v1.colour text",
	"variants_v1.price_paise bigint", "variants_v1.mrp_paise bigint", "variants_v1.position integer", "variants_v1.available integer",
	"variants_v2.id uuid", "variants_v2.product_id uuid", "variants_v2.sku text", "variants_v2.size text", "variants_v2.colour text",
	"variants_v2.price_paise bigint", "variants_v2.mrp_paise bigint", "variants_v2.position integer", "variants_v2.available integer",
	"variants_v2.low_stock_threshold integer",
	// 00112: the price in force at the moment it is read and the end of a live sale (store issue #2).
	"variants_v3.id uuid", "variants_v3.product_id uuid", "variants_v3.sku text", "variants_v3.size text", "variants_v3.colour text",
	"variants_v3.price_paise bigint", "variants_v3.mrp_paise bigint", "variants_v3.position integer", "variants_v3.available integer",
	"variants_v3.low_stock_threshold integer", "variants_v3.offer_ends_at timestamp with time zone",
}

func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

func testPublicViewsUnchanged(t *testing.T, fx *fixtures, mc, store *pgx.Conn) {
	ctx := context.Background()
	for name, want := range viewDefs {
		var got string
		if err := mc.QueryRow(ctx, `SELECT pg_get_viewdef($1::text::regclass, false)`, name).Scan(&got); err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		// Brackets and spacing differ between a hand copy and the server's text, so compare without them.
		strip := func(s string) string {
			return strings.NewReplacer("(", "", ")", "", ",", " ", ";", "").Replace(squash(s))
		}
		if strings.Join(strings.Fields(strip(got)), " ") != strings.Join(strings.Fields(strip(want)), " ") {
			t.Errorf("%s changed:\n got %s\nwant %s", name, squash(got), squash(want))
		}
	}
	rows, err := mc.Query(ctx, `SELECT c.relname::text || '.' || a.attname::text || ' ' || format_type(a.atttypid, a.atttypmod)
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
		WHERE n.nspname = 'catalog_public' ORDER BY c.relname, a.attnum`)
	if err != nil {
		t.Fatal(err)
	}
	var cols []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		cols = append(cols, c)
	}
	rows.Close()
	if strings.Join(cols, "|") != strings.Join(publicColumns, "|") {
		t.Errorf("catalog_public columns changed:\n got %v\nwant %v", cols, publicColumns)
	}

	// A draft, its variants (with a price set) and a deleted product show in neither view.
	draft := fx.product(t, mc, "draft", false)
	deleted := fx.product(t, mc, "active", true)
	dv := fx.variant(t, draft, "active", 3)
	xv := fx.variant(t, deleted, "active", 3)
	var n int
	if err := store.QueryRow(ctx, `SELECT count(*) FROM catalog_public.products_v1 WHERE id = ANY($1::uuid[])`, []string{draft, deleted}).Scan(&n); err != nil || n != 0 {
		t.Errorf("products_v1 shows %d of a draft and a deleted product (%v)", n, err)
	}
	if err := store.QueryRow(ctx, `SELECT count(*) FROM catalog_public.variants_v1 WHERE id = ANY($1::uuid[])`, []string{dv, xv}).Scan(&n); err != nil || n != 0 {
		t.Errorf("variants_v1 shows %d variants of a draft or deleted product (%v)", n, err)
	}
	// The store role has nothing on the new tables.
	for _, table := range []string{"variant_prices", "product_images", "collections", "sub_brands", "product_options"} {
		var can bool
		if err := mc.QueryRow(ctx, `SELECT has_table_privilege('store_api', $1::text, 'SELECT')`, "catalog."+table).Scan(&can); err != nil || can {
			t.Errorf("store_api may read catalog.%s (%v)", table, err)
		}
	}
}

func testSKUForever(t *testing.T, fx *fixtures, mc, mig *pgx.Conn) {
	ctx := context.Background()
	a := fx.product(t, mc, "draft", false)
	b := fx.product(t, mc, "draft", false)
	sku := "TEST-" + strings.ToUpper(randHex(5))
	insert := func(c *pgx.Conn, product, sku, size string) error {
		_, err := c.Exec(ctx, `INSERT INTO catalog.variants (product_id, sku, size) VALUES ($1::uuid, $2::text, $3::text)`, product, sku, size)
		return err
	}
	if err := insert(mc, a, sku, "M"); err != nil {
		t.Fatalf("a new variant with no stock and no price: %v", err)
	}
	// An archived variant keeps its SKU.
	if _, err := mc.Exec(ctx, `UPDATE catalog.variants SET status = 'archived' WHERE sku = $1::text`, sku); err != nil {
		t.Fatal(err)
	}
	wantCode(t, insert(mc, b, sku, "M"), "23505")
	// So does a variant of a soft deleted product.
	if _, err := mc.Exec(ctx, `UPDATE catalog.products SET deleted_at = now() WHERE id = $1::uuid`, a); err != nil {
		t.Fatal(err)
	}
	wantCode(t, insert(mc, b, sku, "L"), "23505")
	// The same size twice on one product is refused while both are active.
	if err := insert(mc, b, "TEST-"+strings.ToUpper(randHex(5)), "M"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, insert(mc, b, "TEST-"+strings.ToUpper(randHex(5)), "m"), "23505")
	// A SKU never changes: the app role may not even name the column, and the trigger stops anyone else.
	wantDenied(t, mc, `UPDATE catalog.variants SET sku = 'TEST-OTHER' WHERE sku = $1::text`, sku)
	tx, err := mig.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `UPDATE catalog.variants SET sku = 'TEST-OTHER' WHERE sku = $1::text`, sku)
	wantCode(t, err, "NR022")
	// Nothing hard deletes a product or a variant.
	wantDenied(t, mc, `DELETE FROM catalog.variants WHERE sku = $1::text`, sku)
	wantDenied(t, mc, `DELETE FROM catalog.products WHERE id = $1::uuid`, a)
}

func testSlugs(t *testing.T, fx *fixtures, mc *pgx.Conn) {
	ctx := context.Background()
	slug := "test-" + randHex(5)
	a := fx.product(t, mc, "draft", false)
	b := fx.product(t, mc, "draft", false)
	setSlug := func(id, slug string) error {
		_, err := mc.Exec(ctx, `UPDATE catalog.products SET slug = $2::text WHERE id = $1::uuid`, id, slug)
		return err
	}
	if err := setSlug(a, slug); err != nil {
		t.Fatal(err)
	}
	wantCode(t, setSlug(b, slug), "23505")
	// A deleted product frees its slug.
	if _, err := mc.Exec(ctx, `UPDATE catalog.products SET deleted_at = now() WHERE id = $1::uuid`, a); err != nil {
		t.Fatal(err)
	}
	if err := setSlug(b, slug); err != nil {
		t.Fatalf("a deleted product should free its slug: %v", err)
	}
	// An old slug is kept once, for one row, forever.
	old := "test-old-" + randHex(4)
	if _, err := mc.Exec(ctx, `INSERT INTO catalog.product_slug_history (old_slug, product_id) VALUES ($1::text, $2::uuid)`, old, a); err != nil {
		t.Fatal(err)
	}
	_, err := mc.Exec(ctx, `INSERT INTO catalog.product_slug_history (old_slug, product_id) VALUES ($1::text, $2::uuid)`, old, b)
	wantCode(t, err, "23505")
}

func testStockRights(t *testing.T, fx *fixtures, mc *pgx.Conn) {
	ctx := context.Background()
	product := fx.product(t, mc, "draft", false)
	v := fx.variant(t, product, "active", 4)
	wantDenied(t, mc, `UPDATE catalog.variants SET stock_on_hand = 99 WHERE id = $1::uuid`, v)
	wantDenied(t, mc, `INSERT INTO catalog.variants (product_id, sku, stock_on_hand) VALUES ($1::uuid, 'TEST-NOSTOCK', 9)`, product)
	// What the app role may still change on a variant.
	if _, err := mc.Exec(ctx, `UPDATE catalog.variants SET low_stock_threshold = 7, status = 'active' WHERE id = $1::uuid`, v); err != nil {
		t.Fatalf("update allowed columns: %v", err)
	}
	// It can read the reservation table and the movement log, and cannot rewrite the log.
	var n int
	if err := mc.QueryRow(ctx, `SELECT count(*) FROM catalog.stock_reservations WHERE variant_id = $1::uuid`, v).Scan(&n); err != nil {
		t.Fatalf("read reservations: %v", err)
	}
	if err := mc.QueryRow(ctx, `SELECT count(*) FROM catalog.stock_movements WHERE variant_id = $1::uuid`, v).Scan(&n); err != nil {
		t.Fatalf("read movements: %v", err)
	}
	wantDenied(t, mc, `UPDATE catalog.stock_movements SET note = 'x' WHERE variant_id = $1::uuid`, v)
	wantDenied(t, mc, `DELETE FROM catalog.stock_movements WHERE variant_id = $1::uuid`, v)
	var truncate bool
	if err := mc.QueryRow(ctx, `SELECT has_table_privilege('mc_api', 'catalog.variant_prices', 'TRUNCATE')`).Scan(&truncate); err != nil || truncate {
		t.Errorf("mc_api may truncate variant_prices (%v)", err)
	}
}

func adjust(ctx context.Context, c interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, v, mode string, qty int, reason, note string, key any) (onHand, delta int, err error) {
	err = c.QueryRow(ctx, `SELECT stock_on_hand, delta FROM catalog.adjust_stock($1::uuid, $2::text, $3::int, $4::text, 'Test Person', NULLIF($5::text, ''), $6::uuid)`,
		v, mode, qty, reason, note, key).Scan(&onHand, &delta)
	return onHand, delta, err
}

func testAdjustStock(t *testing.T, fx *fixtures, mc, store *pgx.Conn) {
	ctx := context.Background()
	product := fx.product(t, mc, "draft", false)
	v := fx.variant(t, product, "active", 5)
	if on, d, err := adjust(ctx, mc, v, "add", 20, "restock", "", nil); err != nil || on != 25 || d != 20 {
		t.Fatalf("add 20: %d %d %v", on, d, err)
	}
	if on, d, err := adjust(ctx, mc, v, "remove", 5, "adjustment", "Damaged in packing", nil); err != nil || on != 20 || d != -5 {
		t.Fatalf("remove 5: %d %d %v", on, d, err)
	}
	if on, d, err := adjust(ctx, mc, v, "set", 3, "adjustment", "Counted the shelf", nil); err != nil || on != 3 || d != -17 {
		t.Fatalf("set 3: %d %d %v", on, d, err)
	}
	var reason, actor, note string
	if err := mc.QueryRow(ctx, `SELECT reason, actor, note FROM catalog.stock_movements WHERE variant_id = $1::uuid AND delta = -17`, v).Scan(&reason, &actor, &note); err != nil ||
		reason != "adjustment" || actor != "Test Person" || note != "Counted the shelf" {
		t.Errorf("movement row: %q %q %q %v", reason, actor, note, err)
	}
	if got := onHand(t, mc, v); got != 3 {
		t.Errorf("on hand = %d, want 3", got)
	}

	// The three refusals.
	_, _, err := adjust(ctx, mc, v, "set", 3, "adjustment", "Same number", nil)
	wantCode(t, err, "NR010")
	_, _, err = adjust(ctx, mc, v, "remove", 4, "adjustment", "Too many", nil)
	wantCode(t, err, "NR011")
	// Bad arguments.
	for name, args := range map[string][]any{
		"sale is never accepted":      {"add", 1, "sale", ""},
		"restock cannot remove":       {"remove", 1, "restock", "Some note"},
		"remove needs a note":         {"remove", 1, "adjustment", ""},
		"adjustment add needs a note": {"add", 1, "adjustment", " "},
		"zero add":                    {"add", 0, "restock", ""},
		"unknown mode":                {"multiply", 2, "restock", ""},
	} {
		_, _, err := adjust(ctx, mc, v, args[0].(string), args[1].(int), args[2].(string), args[3].(string), nil)
		if pgCode(err) != "22023" {
			t.Errorf("%s: got %v, want 22023", name, err)
		}
	}
	// An unknown variant.
	_, _, err = adjust(ctx, mc, randUUID(), "add", 1, "restock", "", nil)
	wantCode(t, err, "NR003")

	// A retry with the same key adds nothing.
	key := randUUID()
	on1, d1, err := adjust(ctx, mc, v, "add", 2, "restock", "", key)
	if err != nil || on1 != 5 || d1 != 2 {
		t.Fatalf("keyed add: %d %d %v", on1, d1, err)
	}
	on2, d2, err := adjust(ctx, mc, v, "add", 2, "restock", "", key)
	if err != nil || on2 != 5 || d2 != 2 {
		t.Fatalf("keyed retry: %d %d %v", on2, d2, err)
	}
	var movements int
	if err := mc.QueryRow(ctx, `SELECT count(*) FROM catalog.stock_movements WHERE variant_id = $1::uuid AND request_key = $2::uuid`, v, key).Scan(&movements); err != nil || movements != 1 {
		t.Errorf("movements for the key = %d, want 1 (%v)", movements, err)
	}

	// Below what carts hold, with a real reservation (reserve_stock only accepts active products).
	active := fx.product(t, mc, "active", false)
	av := fx.variant(t, active, "active", 5)
	if _, err := reserve(store, randUUID(), av, 3, "test-"+randHex(5)); err != nil {
		t.Fatal(err)
	}
	_, _, err = adjust(ctx, mc, av, "remove", 3, "adjustment", "Lost in the post", nil)
	wantCode(t, err, "NR012")
	if !strings.Contains(err.Error(), "BELOW_RESERVED") {
		t.Errorf("message = %v", err)
	}
	if on, _, err := adjust(ctx, mc, av, "remove", 2, "adjustment", "Lost in the post", nil); err != nil || on != 3 {
		t.Errorf("removing down to the held 3: %d %v", on, err)
	}
	_, _, err = adjust(ctx, mc, av, "set", 1, "adjustment", "Count", nil)
	wantCode(t, err, "NR012")
}

func testAdjustParallel(t *testing.T, fx *fixtures) {
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 10
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	mc, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	product := fx.product(t, mc.Conn(), "draft", false)
	mc.Release()
	v := fx.variant(t, product, "active", 0)

	const workers = 50
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			// Ten of the fifty remove one, the rest add two: 40 * 2 - 10 = 70.
			mode, qty, reason, note := "add", 2, "restock", ""
			if i%5 == 0 {
				mode, qty, reason, note = "remove", 1, "adjustment", "Parallel test"
				// Make sure there is something to remove first.
				if _, _, err := adjust(ctx, pool, v, "add", 1, "restock", "", nil); err != nil {
					errs <- err
					return
				}
			}
			_, _, err := adjust(ctx, pool, v, mode, qty, reason, note, nil)
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("parallel adjustment failed: %v", err)
		}
	}
	// 40 adds of 2, 10 extra adds of 1 and 10 removes of 1.
	var onHandNow, sum int
	if err := pool.QueryRow(ctx, `SELECT stock_on_hand FROM catalog.variants WHERE id = $1::uuid`, v).Scan(&onHandNow); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(delta), 0)::int FROM catalog.stock_movements WHERE variant_id = $1::uuid`, v).Scan(&sum); err != nil {
		t.Fatal(err)
	}
	if want := 40*2 + 10 - 10; onHandNow != want || sum != want {
		t.Errorf("on hand %d and movements %d, both should be %d", onHandNow, sum, want)
	}
}

func testPriceHistory(t *testing.T, fx *fixtures, mc *pgx.Conn) {
	ctx := context.Background()
	product := fx.product(t, mc, "draft", false)
	v := fx.variant(t, product, "active", 0)
	insert := func(kind string, price, mrp int64, starts string, ends any, key any) (string, error) {
		var id string
		err := mc.QueryRow(ctx, `INSERT INTO catalog.variant_prices (variant_id, kind, price_paise, mrp_paise, starts_at, ends_at, request_key)
			VALUES ($1::uuid, $2::text, $3::bigint, $4::bigint, $5::timestamptz, $6::timestamptz, $7::uuid) RETURNING id::text`,
			v, kind, price, mrp, starts, ends, key).Scan(&id)
		return id, err
	}
	regular, err := insert("regular", 149900, 179900, "2026-01-01T00:00:00Z", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Rules in the table itself.
	_, err = insert("sale", 99900, 179900, "2026-02-01T00:00:00Z", nil, nil)
	wantCode(t, err, "23514") // a sale needs an end
	_, err = insert("sale", 99900, 179900, "2026-02-01T00:00:00Z", "2026-01-01T00:00:00Z", nil)
	wantCode(t, err, "23514") // ends before it starts
	_, err = insert("regular", 199900, 179900, "2026-03-01T00:00:00Z", nil, nil)
	wantCode(t, err, "23514") // MRP below price
	_, err = insert("regular", 0, 179900, "2026-03-01T00:00:00Z", nil, nil)
	wantCode(t, err, "23514")
	key := randUUID()
	if _, err := insert("sale", 99900, 179900, "2026-02-01T00:00:00Z", "2026-02-10T00:00:00Z", key); err != nil {
		t.Fatal(err)
	}
	_, err = insert("sale", 89900, 179900, "2026-03-01T00:00:00Z", "2026-03-10T00:00:00Z", key)
	wantCode(t, err, "23505") // the same retry key twice

	// Append only: no delete, and only the end and the cancel columns change.
	wantDenied(t, mc, `DELETE FROM catalog.variant_prices WHERE id = $1::uuid`, regular)
	_, err = mc.Exec(ctx, `UPDATE catalog.variant_prices SET price_paise = 1000 WHERE id = $1::uuid`, regular)
	wantCode(t, err, "NR021")
	_, err = mc.Exec(ctx, `UPDATE catalog.variant_prices SET note = 'edited' WHERE id = $1::uuid`, regular)
	wantCode(t, err, "NR021")
	if _, err := mc.Exec(ctx, `UPDATE catalog.variant_prices SET ends_at = '2026-06-01T00:00:00Z' WHERE id = $1::uuid`, regular); err != nil {
		t.Fatalf("closing a row: %v", err)
	}
	if _, err := mc.Exec(ctx, `UPDATE catalog.variant_prices SET cancelled_at = now() WHERE id = $1::uuid`, regular); err != nil {
		t.Fatalf("cancelling a row: %v", err)
	}
	if _, err := mc.Exec(ctx, `UPDATE catalog.variant_prices SET cancelled_at = NULL, ends_at = NULL WHERE id = $1::uuid`, regular); err != nil {
		t.Fatalf("reopening a row: %v", err)
	}

	// The SQL rule and the Go rule give the same answer at every moment of the history.
	more := []struct {
		kind              string
		price, mrp        int64
		starts            string
		ends              any
		cancelled, reopen bool
	}{
		{"regular", 139900, 179900, "2026-04-01T00:00:00Z", nil, false, false},
		{"sale", 79900, 179900, "2026-04-05T00:00:00Z", "2026-04-08T00:00:00Z", false, false},
		{"sale", 69900, 179900, "2026-04-06T00:00:00Z", "2026-04-07T00:00:00Z", false, false},
		{"regular", 129900, 179900, "2026-05-01T00:00:00Z", nil, true, false},
	}
	for _, m := range more {
		id, err := insert(m.kind, m.price, m.mrp, m.starts, m.ends, nil)
		if err != nil {
			t.Fatal(err)
		}
		if m.cancelled {
			if _, err := mc.Exec(ctx, `UPDATE catalog.variant_prices SET cancelled_at = now() WHERE id = $1::uuid`, id); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := mc.Exec(ctx, `UPDATE catalog.variant_prices SET ends_at = '2026-04-01T00:00:00Z' WHERE id = $1::uuid`, regular); err != nil {
		t.Fatal(err)
	}
	rows, err := mc.Query(ctx, `SELECT id::text, kind, price_paise, mrp_paise, starts_at, ends_at FROM catalog.variant_prices
		WHERE variant_id = $1::uuid AND cancelled_at IS NULL`, v)
	if err != nil {
		t.Fatal(err)
	}
	var live []catalog.PriceRow
	for rows.Next() {
		var r catalog.PriceRow
		if err := rows.Scan(&r.ID, &r.Kind, &r.Price, &r.MRP, &r.Starts, &r.Ends); err != nil {
			t.Fatal(err)
		}
		live = append(live, r)
	}
	rows.Close()
	for _, when := range []string{"2025-12-31T00:00:00Z", "2026-01-01T00:00:00Z", "2026-02-05T00:00:00Z", "2026-02-10T00:00:00Z", "2026-03-15T00:00:00Z",
		"2026-04-01T00:00:00Z", "2026-04-05T12:00:00Z", "2026-04-06T12:00:00Z", "2026-04-07T00:00:00Z", "2026-04-09T00:00:00Z", "2026-06-01T00:00:00Z"} {
		at, _ := time.Parse(time.RFC3339, when)
		var sqlPrice *int64
		err := mc.QueryRow(ctx, `SELECT price_paise FROM catalog.effective_price($1::uuid, $2::timestamptz) AS e(price_paise, mrp_paise, kind, starts_at, ends_at)`, v, at).Scan(&sqlPrice)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal(err)
		}
		goRow := catalog.EffectivePrice(live, at)
		switch {
		case goRow == nil && sqlPrice != nil:
			t.Errorf("%s: SQL says %d, Go says no price", when, *sqlPrice)
		case goRow != nil && (sqlPrice == nil || *sqlPrice != goRow.Price):
			t.Errorf("%s: Go says %d, SQL says %v", when, goRow.Price, sqlPrice)
		}
	}
}

func testActiveGuard(t *testing.T, fx *fixtures, mc *pgx.Conn) {
	ctx := context.Background()
	publish := func(id string) error {
		_, err := mc.Exec(ctx, `UPDATE catalog.products SET status = 'active' WHERE id = $1::uuid`, id)
		return err
	}
	empty := fx.product(t, mc, "draft", false)
	wantCode(t, publish(empty), "NR020") // no variant

	product := fx.product(t, mc, "draft", false)
	if _, err := mc.Exec(ctx, `INSERT INTO catalog.variants (product_id, sku, size) VALUES ($1::uuid, $2::text, 'M')`, product, "TEST-"+strings.ToUpper(randHex(5))); err != nil {
		t.Fatal(err)
	}
	wantCode(t, publish(product), "NR020") // a variant with no live price

	var vid string
	if err := mc.QueryRow(ctx, `SELECT id::text FROM catalog.variants WHERE product_id = $1::uuid`, product).Scan(&vid); err != nil {
		t.Fatal(err)
	}
	if _, err := mc.Exec(ctx, `UPDATE catalog.variants SET price_paise = 149900, mrp_paise = 179900 WHERE id = $1::uuid`, vid); err != nil {
		t.Fatal(err)
	}
	// An archived variant without a price does not block.
	if _, err := mc.Exec(ctx, `INSERT INTO catalog.variants (product_id, sku, size, status) VALUES ($1::uuid, $2::text, 'L', 'archived')`, product, "TEST-"+strings.ToUpper(randHex(5))); err != nil {
		t.Fatal(err)
	}
	if err := publish(product); err != nil {
		t.Fatalf("a priced active variant should publish: %v", err)
	}
}

func testCollectionOrder(t *testing.T, fx *fixtures, mc *pgx.Conn) {
	ctx := context.Background()
	var cid string
	if err := mc.QueryRow(ctx, `INSERT INTO catalog.collections (slug, name, position) VALUES ($1::text, 'Test collection', 0) RETURNING id::text`, "test-"+randHex(5)).Scan(&cid); err != nil {
		t.Fatal(err)
	}
	fx.collections = append(fx.collections, cid)
	var ps []string
	for i := 0; i < 3; i++ {
		p := fx.product(t, mc, "draft", false)
		ps = append(ps, p)
		if _, err := mc.Exec(ctx, `INSERT INTO catalog.collection_products (collection_id, product_id, position) VALUES ($1::uuid, $2::uuid, $3::int)`, cid, p, i); err != nil {
			t.Fatal(err)
		}
	}
	// Swapping two positions inside one transaction works because the key is checked at commit.
	tx, err := mc.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range [][2]any{{ps[0], 1}, {ps[1], 0}} {
		if _, err := tx.Exec(ctx, `UPDATE catalog.collection_products SET position = $3::int WHERE collection_id = $1::uuid AND product_id = $2::uuid`, cid, s[0], s[1]); err != nil {
			t.Fatalf("swap: %v", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit swap: %v", err)
	}
	// Two products at one position cannot be committed.
	_, err = mc.Exec(ctx, `UPDATE catalog.collection_products SET position = 2 WHERE collection_id = $1::uuid AND product_id = $2::uuid`, cid, ps[0])
	wantCode(t, err, "23505")
}

func testStockStateParity(t *testing.T, mc *pgx.Conn) {
	ctx := context.Background()
	for _, c := range [][2]int{{0, 5}, {1, 5}, {5, 5}, {6, 5}, {0, 0}, {1, 0}, {-2, 5}, {3, 10000}} {
		var got string
		if err := mc.QueryRow(ctx, `SELECT catalog.stock_state($1::int, $2::int)`, c[0], c[1]).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if want := catalog.VariantStockState(c[0], c[1]); got != want {
			t.Errorf("stock_state(%d, %d) = %s in SQL and %s in Go", c[0], c[1], got, want)
		}
	}
}

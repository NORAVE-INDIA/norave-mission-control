package db

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	"github.com/pressly/goose/v3"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/contract"
)

// TestDatabase checks Mission Control's grants, stock functions, public views
// and the store contract against the shared Neon dev branch. It runs only when
// NORAVE_DB_TESTS=1 and then loads backend/.env (DATABASE_URL as mc_api,
// MIGRATION_DATABASE_URL as mc_migrator, PEER_DATABASE_URL as store_api).
//
// It never drops, truncates or changes rows it did not create. Fixtures use
// random names (slugs test-<hex>, skus TEST-<HEX>) and are removed at the end
// through the migrator role. The one exception is the lifecycle subtest: it
// needs real orders, the store tables are append only for every credential
// the test holds, and an order line must keep pointing at an existing variant
// (the nightly orphan check would fail otherwise). So that subtest leaves its
// orders in commerce and its product archived and soft deleted in catalog,
// with the sample email test-<hex>@example.invalid.
//
// NORAVE_DB_MIGRATION_CYCLE=1 also runs migrations_cycle, which wipes this
// app's tables on dev (goose up, down to 0, up). Run go run ./cmd/seed after.
func TestDatabase(t *testing.T) {
	if os.Getenv("NORAVE_DB_TESTS") != "1" {
		t.Skip("set NORAVE_DB_TESTS=1 to run the database tests (they use the shared Neon dev branch)")
	}
	// No override: variables already in the environment win. A missing file is fine.
	_ = godotenv.Load("../.env")

	mc := connect(t, "DATABASE_URL", "mc_api")
	mig := connect(t, "MIGRATION_DATABASE_URL", "mc_migrator")
	store := connect(t, "PEER_DATABASE_URL", "store_api")
	ctx := context.Background()

	var peerReady bool
	err := mc.QueryRow(ctx, `SELECT to_regclass('commerce.orders') IS NOT NULL AND to_regclass('commerce.order_lines') IS NOT NULL
		AND to_regclass('commerce.order_events') IS NOT NULL AND to_regclass('analytics.events') IS NOT NULL`).Scan(&peerReady)
	if err != nil {
		t.Fatalf("check store tables: %v", err)
	}
	if !peerReady {
		t.Skip("the store tables are missing: run the other repo's migrations first")
	}

	fx := &fixtures{mig: mig}
	t.Cleanup(func() { fx.cleanup(t, mig) })

	t.Run("mc_api_privileges", func(t *testing.T) { testAPIPrivileges(t, mc) })
	t.Run("mc_migrator_privileges", func(t *testing.T) { testMigratorPrivileges(t, mig) })
	t.Run("stock_functions", func(t *testing.T) { testStockFunctions(t, fx, mc, store) })
	t.Run("lifecycle_through_transition_order", func(t *testing.T) { testLifecycle(t, fx, mc, store) })
	t.Run("public_views", func(t *testing.T) { testViews(t, fx, mc, store) })
	t.Run("contract_snapshot", func(t *testing.T) { testContract(t, mc) })

	if os.Getenv("NORAVE_DB_MIGRATION_CYCLE") == "1" {
		t.Run("migrations_cycle", func(t *testing.T) { testMigrationsCycle(t) })
	} else {
		t.Run("migrations_cycle", func(t *testing.T) {
			t.Skip("set NORAVE_DB_MIGRATION_CYCLE=1 to run up, down to 0, up (it wipes this app's tables on dev)")
		})
	}
}

func testAPIPrivileges(t *testing.T, mc *pgx.Conn) {
	ctx := context.Background()

	// Store tables: read only. The goose bookkeeping table is for the migrator and backups only.
	rows, err := mc.Query(ctx, `
		SELECT n.nspname || '.' || c.relname,
		       has_table_privilege(current_user, c.oid, 'SELECT'),
		       has_table_privilege(current_user, c.oid, 'INSERT'),
		       has_table_privilege(current_user, c.oid, 'UPDATE'),
		       has_table_privilege(current_user, c.oid, 'DELETE')
		  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname IN ('commerce', 'analytics') AND c.relkind IN ('r', 'p')
		   AND c.relname NOT LIKE '%goose_db_version'
		 ORDER BY 1`)
	if err != nil {
		t.Fatalf("read privileges: %v", err)
	}
	storeOnly := map[string]bool{}
	for _, n := range []string{"internal_events", "internal_nonces", "addresses", "auth_attempts", "auth_flows", "bags", "customer_identities",
		"customer_passwords", "customer_tokens", "email_codes", "shopper_sessions",
		// A shopper's saved sizes (no screen here yet) and the wrong redeem code counter (store only).
		"customer_sizes", "code_tries",
		// Column grants only: share openings without the viewer's key, sent emails without the unsubscribe hash. Share codes never.
		"share_codes", "share_views", "message_sends"} {
		storeOnly["commerce."+n] = true
	}
	seen := 0
	for rows.Next() {
		var name string
		var sel, ins, upd, del bool
		if err := rows.Scan(&name, &sel, &ins, &upd, &del); err != nil {
			t.Fatal(err)
		}
		seen++
		// Tables the store keeps from Mission Control on purpose, wholly or to a few columns (column grants make the
		// table check false): the signed call tables (S5b), and the shopper's sign in secrets, sessions, codes,
		// passwords and saved addresses (S8b, S9a). Mission Control reads what it shows through column grants and
		// views, and erases a person through DELETE on commerce.customers (S7e).
		if !sel && !storeOnly[name] {
			t.Errorf("mc_api cannot SELECT %s", name)
		}
		if ins || upd || (del && name != "commerce.customers") {
			t.Errorf("mc_api may write %s (insert %v, update %v, delete %v)", name, ins, upd, del)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if seen == 0 {
		t.Fatal("no commerce or analytics tables found")
	}

	stockFns := []string{
		"catalog.reserve_stock(uuid, uuid, integer, text, integer)",
		"catalog.release_stock(uuid, uuid)",
		"catalog.commit_stock(uuid, uuid)",
		"catalog.restock_reservation(uuid, uuid, text)",
	}
	for _, fn := range stockFns {
		var can bool
		if err := mc.QueryRow(ctx, `SELECT has_function_privilege(current_user, $1::text::regprocedure, 'EXECUTE')`, fn).Scan(&can); err != nil {
			t.Fatalf("check %s: %v", fn, err)
		}
		if can {
			t.Errorf("mc_api may EXECUTE %s", fn)
		}
	}
	var canTransition bool
	err = mc.QueryRow(ctx, `SELECT to_regprocedure('commerce.transition_order(uuid, text, text, text, text, text, integer)') IS NOT NULL
		AND has_function_privilege(current_user, 'commerce.transition_order(uuid, text, text, text, text, text, integer)'::regprocedure, 'EXECUTE')`).Scan(&canTransition)
	if err != nil {
		t.Fatalf("check transition_order: %v", err)
	}
	if !canTransition {
		t.Error("mc_api cannot EXECUTE commerce.transition_order (does it exist yet?)")
	}

	// Append only tables.
	wantDenied(t, mc, `UPDATE admin.audit_log SET action = action WHERE false`)
	wantDenied(t, mc, `DELETE FROM admin.audit_log WHERE false`)
	wantDenied(t, mc, `UPDATE catalog.stock_movements SET note = note WHERE false`)
	wantDenied(t, mc, `DELETE FROM catalog.stock_movements WHERE false`)
	// Store tables and schemas.
	wantDenied(t, mc, `UPDATE commerce.orders SET cancel_reason = cancel_reason WHERE false`)
	wantDenied(t, mc, `CREATE TABLE catalog.nope (id int)`)
	// The hidden columns of the tables it reads in part.
	wantDenied(t, mc, `SELECT code_hash FROM commerce.share_codes WHERE false`)
	wantDenied(t, mc, `SELECT token_hash FROM commerce.share_views WHERE false`)
	wantDenied(t, mc, `SELECT unsub_hash FROM commerce.message_sends WHERE false`)

	var creatable []string
	crows, err := mc.Query(ctx, `SELECT nspname::text FROM pg_namespace
		 WHERE has_schema_privilege(current_user, oid, 'CREATE')
		   AND nspname NOT LIKE 'pg\_%' AND nspname <> 'information_schema'`)
	if err != nil {
		t.Fatal(err)
	}
	for crows.Next() {
		var s string
		if err := crows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		creatable = append(creatable, s)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(creatable) > 0 {
		t.Errorf("mc_api may CREATE in schemas: %s", strings.Join(creatable, ", "))
	}
}

func testMigratorPrivileges(t *testing.T, mig *pgx.Conn) {
	ctx := context.Background()
	for _, schema := range []string{"commerce", "analytics"} {
		var can bool
		if err := mig.QueryRow(ctx, `SELECT has_schema_privilege(current_user, $1::text, 'CREATE')`, schema).Scan(&can); err != nil {
			t.Fatal(err)
		}
		if can {
			t.Errorf("mc_migrator may CREATE in schema %s", schema)
		}
	}
	wantDenied(t, mig, `ALTER TABLE commerce.orders ADD COLUMN x int`)
	wantDenied(t, mig, `CREATE TABLE commerce.nope (id int)`)
}

func testStockFunctions(t *testing.T, fx *fixtures, mc, store *pgx.Conn) {
	ctx := context.Background()
	// Committing and releasing stock happen only inside the order steps (as their owner), never as the store
	// (opening check 2, S14b): the store reserves, nothing more. Called here as the owner, the way those steps do.
	asOwner := func(t *testing.T, f func(c *pgx.Conn)) {
		t.Helper()
		if _, err := fx.mig.Exec(ctx, `SET ROLE stock_owner`); err != nil {
			t.Fatalf("act as the stock owner: %v", err)
		}
		defer func() { _, _ = fx.mig.Exec(ctx, `RESET ROLE`) }()
		f(fx.mig)
	}
	for _, fn := range []string{"catalog.commit_stock(uuid, uuid)", "catalog.release_stock(uuid, uuid)", "catalog.free_batch_pieces(uuid)"} {
		var can bool
		if err := mc.QueryRow(ctx, `SELECT has_function_privilege('store_api', $1::text::regprocedure, 'EXECUTE')`, fn).Scan(&can); err != nil {
			t.Fatalf("check %s: %v", fn, err)
		}
		if can {
			t.Errorf("the store can run %s; only the order steps may", fn)
		}
	}
	session := "test-" + randHex(6)
	product := fx.product(t, mc, "active", false)

	t.Run("reserve_then_commit", func(t *testing.T) {
		v := fx.variant(t, product, "active", 5)
		order := randUUID()
		res, err := reserve(store, order, v, 2, session)
		if err != nil {
			t.Fatalf("reserve: %v", err)
		}
		if got := available(t, store, v); got != 3 {
			t.Fatalf("available after reserve = %d, want 3", got)
		}
		if got := onHand(t, mc, v); got != 5 {
			t.Fatalf("on hand after reserve = %d, want 5", got)
		}
		asOwner(t, func(c *pgx.Conn) {
			if _, err := c.Exec(ctx, `SELECT catalog.commit_stock($1::uuid, $2::uuid)`, res, order); err != nil {
				t.Fatalf("commit: %v", err)
			}
		})
		if got := onHand(t, mc, v); got != 3 {
			t.Fatalf("on hand after commit = %d, want 3", got)
		}
		if got := available(t, store, v); got != 3 {
			t.Fatalf("available after commit = %d, want 3", got)
		}
		var delta int
		var reason string
		err = mc.QueryRow(ctx, `SELECT delta, reason FROM catalog.stock_movements WHERE reservation_id = $1::uuid`, res).Scan(&delta, &reason)
		if err != nil || delta != -2 || reason != "sale" {
			t.Fatalf("sale movement = (%d, %q, %v), want (-2, sale, nil)", delta, reason, err)
		}
		// Committing again is a no op.
		asOwner(t, func(c *pgx.Conn) {
			if _, err := c.Exec(ctx, `SELECT catalog.commit_stock($1::uuid, $2::uuid)`, res, order); err != nil {
				t.Fatalf("second commit: %v", err)
			}
		})
		if got := onHand(t, mc, v); got != 3 {
			t.Fatalf("on hand after second commit = %d, want 3", got)
		}
	})

	t.Run("over_reserve", func(t *testing.T) {
		v := fx.variant(t, product, "active", 5)
		_, err := reserve(store, randUUID(), v, 6, session)
		wantCode(t, err, "NR001")
	})

	t.Run("bad_arguments", func(t *testing.T) {
		v := fx.variant(t, product, "active", 5)
		for _, qty := range []int{0, 11} {
			_, err := reserve(store, randUUID(), v, qty, session)
			wantCode(t, err, "22023")
		}
		_, err := store.Exec(ctx, `SELECT catalog.reserve_stock($1::uuid, $2::uuid, 1, $3::text, 31)`, randUUID(), v, session)
		wantCode(t, err, "22023")
		// store_api has no EXECUTE on restock_reservation, so it is refused before the reason is checked.
		_, err = store.Exec(ctx, `SELECT catalog.restock_reservation($1::uuid, $2::uuid, 'return')`, randUUID(), randUUID())
		wantCode(t, err, "42501")
	})

	t.Run("unavailable_variant", func(t *testing.T) {
		draft := fx.product(t, mc, "draft", false)
		deleted := fx.product(t, mc, "active", true)
		cases := map[string]string{
			"draft product":    fx.variant(t, draft, "active", 5),
			"deleted product":  fx.variant(t, deleted, "active", 5),
			"archived variant": fx.variant(t, product, "archived", 5),
		}
		for name, v := range cases {
			_, err := reserve(store, randUUID(), v, 1, session)
			if pgCode(err) != "NR003" {
				t.Errorf("%s: want NR003, got %v", name, err)
			}
		}
		_, err := reserve(store, randUUID(), randUUID(), 1, session)
		wantCode(t, err, "NR003")
	})

	t.Run("idempotent_reserve", func(t *testing.T) {
		v := fx.variant(t, product, "active", 5)
		order := randUUID()
		first, err := reserve(store, order, v, 2, session)
		if err != nil {
			t.Fatal(err)
		}
		second, err := reserve(store, order, v, 2, session)
		if err != nil {
			t.Fatal(err)
		}
		if first != second {
			t.Fatalf("retry returned %s, want the same id %s", second, first)
		}
		if got := available(t, store, v); got != 3 {
			t.Fatalf("available = %d, want 3 (one hold of 2)", got)
		}
		// A different quantity replaces the hold.
		third, err := reserve(store, order, v, 1, session)
		if err != nil {
			t.Fatal(err)
		}
		if third == first {
			t.Fatal("a new quantity should create a new reservation")
		}
		if got := available(t, store, v); got != 4 {
			t.Fatalf("available = %d, want 4 after replacing the hold", got)
		}
	})

	t.Run("too_many_reservations_per_session", func(t *testing.T) {
		v := fx.variant(t, product, "active", 40)
		busy := "test-" + randHex(6)
		for i := 0; i < 20; i++ {
			if _, err := reserve(store, randUUID(), v, 1, busy); err != nil {
				t.Fatalf("reservation %d: %v", i+1, err)
			}
		}
		_, err := reserve(store, randUUID(), v, 1, busy)
		wantCode(t, err, "NR002")
	})

	t.Run("release", func(t *testing.T) {
		v := fx.variant(t, product, "active", 5)
		order := randUUID()
		res, err := reserve(store, order, v, 1, session)
		if err != nil {
			t.Fatal(err)
		}
		asOwner(t, func(c *pgx.Conn) {
			for i, want := range []bool{true, false} {
				var got bool
				err := c.QueryRow(ctx, `SELECT catalog.release_stock($1::uuid, $2::uuid)`, res, order).Scan(&got)
				if err != nil || got != want {
					t.Fatalf("release call %d = (%v, %v), want %v", i+1, got, err, want)
				}
			}
		})
		if got := available(t, store, v); got != 5 {
			t.Fatalf("available after release = %d, want 5", got)
		}
		asOwner(t, func(c *pgx.Conn) {
			_, err = c.Exec(ctx, `SELECT catalog.release_stock($1::uuid, $2::uuid)`, res, randUUID())
		})
		wantCode(t, err, "NR004")
	})
}

// testLifecycle walks one order through commerce.transition_order, which
// commits and restocks stock through the stock functions.
func testLifecycle(t *testing.T, fx *fixtures, mc, store *pgx.Conn) {
	ctx := context.Background()
	var ok bool
	if err := mc.QueryRow(ctx, `SELECT to_regprocedure('commerce.transition_order(uuid, text, text, text, text, text, integer)') IS NOT NULL`).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Skip("commerce.transition_order is missing: run the store's migrations first")
	}

	product := fx.product(t, mc, "active", false)
	// Orders keep pointing at these variants, so they are archived at the end, not removed.
	fx.products = fx.products[:len(fx.products)-1]
	fx.retired = append(fx.retired, product)
	v := fx.variant(t, product, "active", 5)

	var order string
	err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, subtotal_paise, total_paise)
		VALUES ($1::text::public.citext, 149900, 149900) RETURNING id::text`, "test-"+randHex(6)+"@example.invalid").Scan(&order)
	if err != nil {
		t.Fatalf("create order as the store: %v", err)
	}
	res, err := reserve(store, order, v, 1, "test-"+randHex(6))
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Exec(ctx, `INSERT INTO commerce.order_lines
		(order_id, variant_id, reservation_id, product_name, sku, unit_price_paise, quantity, line_total_paise)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'Test product', 'TEST-LINE', 149900, 1, 149900)`, order, v, res)
	if err != nil {
		t.Fatalf("create order line as the store: %v", err)
	}

	transition := func(conn *pgx.Conn, to, actor string, courier, awb any) (int, error) {
		var version int
		err := conn.QueryRow(ctx, `SELECT commerce.transition_order($1::uuid, $2::text, $3::text, NULL::text, $4::text, $5::text)`,
			order, to, actor, courier, awb).Scan(&version)
		return version, err
	}
	staff := "mc:" + randUUID()

	// Who may do what follows the real login, never the actor text.
	_, err = transition(mc, "paid", "store", nil, nil)
	wantCode(t, err, "42501") // Mission Control cannot pose as the store
	_, err = transition(mc, "paid", staff, nil, nil)
	wantCode(t, err, "NR005") // only the store marks an order paid
	_, err = transition(store, "paid", staff, nil, nil)
	wantCode(t, err, "42501") // the store cannot pose as staff

	if _, err := transition(store, "paid", "store", nil, nil); err != nil {
		t.Fatalf("pending_payment to paid: %v", err)
	}
	if got := onHand(t, mc, v); got != 4 {
		t.Fatalf("on hand after paid = %d, want 4", got)
	}
	_, err = transition(store, "packed", "store", nil, nil)
	wantCode(t, err, "NR005") // packing and shipping belong to Mission Control
	if _, err := transition(mc, "packed", staff, nil, nil); err != nil {
		t.Fatalf("paid to packed: %v", err)
	}
	_, err = transition(mc, "shipped", staff, nil, nil)
	wantCode(t, err, "22023") // courier and awb are required
	if _, err := transition(mc, "shipped", staff, "Test courier", "TESTAWB"+randHex(3)); err != nil {
		t.Fatalf("packed to shipped: %v", err)
	}
	if _, err := transition(mc, "delivered", staff, nil, nil); err != nil {
		t.Fatalf("shipped to delivered: %v", err)
	}
	if _, err := transition(mc, "returned", staff, nil, nil); err != nil {
		t.Fatalf("delivered to returned: %v", err)
	}
	var status string
	if err := mc.QueryRow(ctx, `SELECT status FROM commerce.orders WHERE id = $1::uuid`, order).Scan(&status); err != nil {
		t.Fatalf("read order status: %v", err)
	}
	if status != "returned" {
		t.Fatalf("order status = %q, want returned", status)
	}
	if got := onHand(t, mc, v); got != 5 {
		t.Fatalf("on hand after return = %d, want 5 (restocked)", got)
	}
	var movements int
	err = mc.QueryRow(ctx, `SELECT count(*) FROM catalog.stock_movements WHERE reservation_id = $1::uuid`, res).Scan(&movements)
	if err != nil || movements != 2 {
		t.Fatalf("movements for the reservation = %d (%v), want 2 (sale and return)", movements, err)
	}
}

func testViews(t *testing.T, fx *fixtures, mc, store *pgx.Conn) {
	ctx := context.Background()
	active := fx.product(t, mc, "active", false)
	draft := fx.product(t, mc, "draft", false)
	deleted := fx.product(t, mc, "active", true)

	// Only the active, live product is visible to the store.
	rows, err := store.Query(ctx, `SELECT id::text FROM catalog_public.products_v1 WHERE id = ANY($1::uuid[])`, []string{active, draft, deleted})
	if err != nil {
		t.Fatal(err)
	}
	var visible []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		visible = append(visible, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(visible) != 1 || visible[0] != active {
		t.Fatalf("products_v1 shows %v, want only %s", visible, active)
	}

	live := fx.variant(t, active, "active", 5)
	archived := fx.variant(t, active, "archived", 5)
	onDraft := fx.variant(t, draft, "active", 5)
	onDeleted := fx.variant(t, deleted, "active", 5)
	var n int
	err = store.QueryRow(ctx, `SELECT count(*) FROM catalog_public.variants_v1 WHERE id = ANY($1::uuid[])`,
		[]string{live, archived, onDraft, onDeleted}).Scan(&n)
	if err != nil || n != 1 {
		t.Fatalf("variants_v1 shows %d of the 4 test variants (%v), want 1", n, err)
	}

	// available: live holds count, expired holds do not, and it never goes below zero.
	session := "test-" + randHex(6)
	if _, err := reserve(store, randUUID(), live, 2, session); err != nil {
		t.Fatal(err)
	}
	_, err = mc.Exec(ctx, `INSERT INTO catalog.stock_reservations (variant_id, order_id, session_key, quantity, expires_at)
		VALUES ($1::uuid, $2::uuid, $3::text, 4, now() - interval '5 minutes')`, live, randUUID(), session)
	if err != nil {
		t.Fatal(err)
	}
	if got := available(t, store, live); got != 3 {
		t.Fatalf("available = %d, want 3 (a live hold of 2, an expired hold ignored)", got)
	}
	_, err = mc.Exec(ctx, `INSERT INTO catalog.stock_reservations (variant_id, order_id, session_key, quantity, expires_at)
		VALUES ($1::uuid, $2::uuid, $3::text, 10, now() + interval '10 minutes')`, live, randUUID(), session)
	if err != nil {
		t.Fatal(err)
	}
	if got := available(t, store, live); got != 0 {
		t.Fatalf("available = %d, want 0 (over held stock never shows below zero)", got)
	}

	// The site view shows only the published version.
	base := 2000000 + int(time.Now().UnixNano()%1000000)
	for i, status := range []string{"draft", "archived"} {
		fx.versions = append(fx.versions, base+i)
		_, err := mc.Exec(ctx, `INSERT INTO content.site_versions (version, status, payload) VALUES ($1::int, $2::text, '{}'::jsonb)`, base+i, status)
		if err != nil {
			t.Fatalf("create %s site version: %v", status, err)
		}
	}
	err = store.QueryRow(ctx, `SELECT count(*) FROM content_public.site_v1 WHERE version IN ($1::int, $2::int)`, base, base+1).Scan(&n)
	if err != nil || n != 0 {
		t.Fatalf("site_v1 shows %d unpublished versions (%v), want 0", n, err)
	}
}

func testContract(t *testing.T, mc *pgx.Conn) {
	want, err := os.ReadFile("contract/store_v1.sql")
	if err != nil {
		t.Fatalf("read the committed snapshot: %v", err)
	}
	got, err := contract.Snapshot(context.Background(), mc, contract.StoreSchemas, contract.StoreHeader)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("the other app changed its contract: rerun go run ./cmd/contract and review the diff.\n--- live snapshot ---\n%s", got)
	}
}

func testMigrationsCycle(t *testing.T) {
	// Goose keeps its settings in package globals, so set them for this subtest.
	conn, err := sql.Open("pgx", os.Getenv("MIGRATION_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	goose.SetBaseFS(Migrations)
	goose.SetTableName(VersionTable)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpContext(ctx, conn, "migrations"); err != nil {
		t.Fatalf("first up: %v", err)
	}
	if err := goose.DownToContext(ctx, conn, "migrations", 0); err != nil {
		t.Fatalf("down to 0: %v", err)
	}
	if err := goose.UpContext(ctx, conn, "migrations"); err != nil {
		t.Fatalf("second up: %v", err)
	}
}

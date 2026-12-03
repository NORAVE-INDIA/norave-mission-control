package db

import (
	"context"
	"os"
	"sort"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// TestBatchesDatabase checks pre-order batches (migration 00031) on the shared Neon dev branch: piece numbers are
// given out once, under load, by reserve_batch_pieces only; freed numbers go to the next shopper; a product with
// an open batch stays Pre-order; arrival puts the rest into stock naming the batch; the store sees only the view.
// It runs only with NORAVE_DB_TESTS=1, and every row it makes belongs to a test- product removed at the end.
func TestBatchesDatabase(t *testing.T) {
	if os.Getenv("NORAVE_DB_TESTS") != "1" {
		t.Skip("set NORAVE_DB_TESTS=1 to run the database tests (they use the shared Neon dev branch)")
	}
	_ = godotenv.Load("../.env")
	mc := connect(t, "DATABASE_URL", "mc_api")
	mig := connect(t, "MIGRATION_DATABASE_URL", "mc_migrator")
	store := connect(t, "PEER_DATABASE_URL", "store_api")
	fx := &fixtures{mig: mig}
	t.Cleanup(func() { fx.cleanup(t, mig) })

	t.Run("twenty_at_once_with_five_left", func(t *testing.T) { testBatchUnderLoad(t, fx, mc, store) })
	t.Run("repeats_and_refusals", func(t *testing.T) { testBatchRefusals(t, fx, mc, store) })
	t.Run("freed_numbers_go_to_the_next_shopper", func(t *testing.T) { testBatchFree(t, fx, mc, store) })
	t.Run("open_batch_keeps_pre_order", func(t *testing.T) { testBatchGuard(t, fx, mc) })
	t.Run("arrival_into_stock", func(t *testing.T) { testBatchArrival(t, fx, mc) })
	t.Run("rights", func(t *testing.T) { testBatchRights(t, fx, mc, store) })
	t.Run("the_store_sees_the_open_batch", func(t *testing.T) { testBatchViewPrefersOpen(t, fx, mc, store) })
	t.Run("no_numbers_off_the_store", func(t *testing.T) { testBatchProductOffSale(t, fx, mc, store) })
}

// A higher numbered batch that already closed never hides the one taking reservations now.
func testBatchViewPrefersOpen(t *testing.T, fx *fixtures, mc, store *pgx.Conn) {
	product := fx.product(t, mc, "active", false)
	batch(t, mc, product, "closed", 2, 5)
	batch(t, mc, product, "open", 1, 5)
	var number int
	var taking bool
	if err := store.QueryRow(context.Background(), `SELECT number, taking FROM catalog_public.batches_v1 WHERE product_id = $1::uuid`, product).Scan(&number, &taking); err != nil {
		t.Fatal(err)
	}
	if number != 1 || !taking {
		t.Errorf("the store sees batch %d taking %v, want the open batch 1", number, taking)
	}
}

// A product taken off the store gives out no numbers, even with its batch open; a repeat still answers.
func testBatchProductOffSale(t *testing.T, fx *fixtures, mc, store *pgx.Conn) {
	product := fx.product(t, mc, "active", false)
	v := fx.variant(t, product, "active", 0)
	b := batch(t, mc, product, "open", 1, 5)
	order := randUUID()
	if _, err := reservePieces(store, order, b, v, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := fx.mig.Exec(context.Background(), `UPDATE catalog.products SET deleted_at = now() WHERE id = $1::uuid`, product); err != nil {
		t.Fatal(err)
	}
	_, err := reservePieces(store, randUUID(), b, v, 1)
	wantCode(t, err, "NR003")
	if again, err := reservePieces(store, order, b, v, 1); err != nil || len(again) != 1 {
		t.Errorf("a repeat for a product taken off the store: %v %v", again, err)
	}
}

// batch makes a batch for a product as Mission Control does, closing tomorrow.
func batch(t *testing.T, mc *pgx.Conn, productID, state string, number, pieces int) string {
	t.Helper()
	var id string
	err := mc.QueryRow(context.Background(),
		`INSERT INTO catalog.batches (product_id, number, pieces, go_ahead, opens_at, closes_at, dispatch_by, state)
		 VALUES ($1::uuid, $2::int, $3::int, 1, now() - interval '1 hour', now() + interval '1 day', current_date + 30, $4::text)
		 RETURNING id::text`, productID, number, pieces, state).Scan(&id)
	if err != nil {
		t.Fatalf("create test batch: %v", err)
	}
	return id
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func reservePieces(q querier, orderID, batchID, variantID string, qty int) ([]int32, error) {
	var nums []int32
	err := q.QueryRow(context.Background(), `SELECT catalog.reserve_batch_pieces($1::uuid, $2::uuid, $3::uuid, $4::int)`,
		orderID, batchID, variantID, qty).Scan(&nums)
	return nums, err
}

func storePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(os.Getenv("PEER_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 20
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func testBatchUnderLoad(t *testing.T, fx *fixtures, mc, store *pgx.Conn) {
	ctx := context.Background()
	product := fx.product(t, mc, "active", false)
	v := fx.variant(t, product, "active", 0)
	b := batch(t, mc, product, "open", 1, 25)
	// 20 of the 25 are already held, so 5 are left.
	for _, q := range []int{10, 10} {
		if _, err := reservePieces(store, randUUID(), b, v, q); err != nil {
			t.Fatal(err)
		}
	}

	pool := storePool(t)
	const shoppers = 20
	var wg sync.WaitGroup
	type result struct {
		nums []int32
		err  error
	}
	results := make(chan result, shoppers)
	start := make(chan struct{})
	for i := 0; i < shoppers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			nums, err := reservePieces(pool, randUUID(), b, v, 1)
			results <- result{nums, err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	var got []int
	full := 0
	for r := range results {
		switch {
		case r.err == nil && len(r.nums) == 1:
			got = append(got, int(r.nums[0]))
		case pgCode(r.err) == "NR042":
			full++
		default:
			t.Errorf("unexpected answer: %v %v", r.nums, r.err)
		}
	}
	sort.Ints(got)
	if len(got) != 5 || full != 15 {
		t.Fatalf("got %d numbers %v and %d full, want 5 and 15", len(got), got, full)
	}
	for i, n := range got {
		if n != 21+i {
			t.Errorf("numbers %v, want 21 to 25 once each", got)
			break
		}
	}

	// The store's count is the database's count, and the batch no longer takes reservations.
	var held int
	var taking bool
	if err := store.QueryRow(ctx, `SELECT held, taking FROM catalog_public.batches_v1 WHERE product_id = $1::uuid`, product).Scan(&held, &taking); err != nil {
		t.Fatal(err)
	}
	var inDB int
	if err := mc.QueryRow(ctx, `SELECT count(*) FROM catalog.batch_pieces WHERE batch_id = $1::uuid AND state = 'held'`, b).Scan(&inDB); err != nil {
		t.Fatal(err)
	}
	if held != 25 || inDB != 25 || taking {
		t.Errorf("view held %d, database %d, taking %v; want 25, 25, false", held, inDB, taking)
	}
}

func testBatchRefusals(t *testing.T, fx *fixtures, mc, store *pgx.Conn) {
	product := fx.product(t, mc, "active", false)
	v := fx.variant(t, product, "active", 0)
	b := batch(t, mc, product, "open", 1, 10)

	order := randUUID()
	first, err := reservePieces(store, order, b, v, 2)
	if err != nil || len(first) != 2 || first[0] != 1 || first[1] != 2 {
		t.Fatalf("first reserve: %v %v", first, err)
	}
	again, err := reservePieces(store, order, b, v, 2)
	if err != nil || len(again) != 2 || again[0] != 1 || again[1] != 2 {
		t.Errorf("a repeat should return the same numbers: %v %v", again, err)
	}
	_, err = reservePieces(store, order, b, v, 3)
	wantCode(t, err, "NR005")

	_, err = reservePieces(store, randUUID(), b, v, 9)
	wantCode(t, err, "NR042")
	_, err = reservePieces(store, randUUID(), b, v, 11)
	wantCode(t, err, "22023")
	_, err = reservePieces(store, randUUID(), randUUID(), v, 1)
	wantCode(t, err, "NR040")

	// A size of another product.
	other := fx.product(t, mc, "active", false)
	ov := fx.variant(t, other, "active", 0)
	_, err = reservePieces(store, randUUID(), b, ov, 1)
	wantCode(t, err, "NR003")

	// Past its closing time, and closed by hand. A repeat still answers after closing.
	if _, err := mc.Exec(context.Background(), `UPDATE catalog.batches SET opens_at = now() - interval '2 days', closes_at = now() - interval '1 minute' WHERE id = $1::uuid`, b); err != nil {
		t.Fatal(err)
	}
	_, err = reservePieces(store, randUUID(), b, v, 1)
	wantCode(t, err, "NR041")
	if again, err := reservePieces(store, order, b, v, 2); err != nil || len(again) != 2 {
		t.Errorf("a repeat after closing: %v %v", again, err)
	}
	planned := batch(t, mc, product, "planned", 2, 10)
	_, err = reservePieces(store, randUUID(), planned, v, 1)
	wantCode(t, err, "NR041")
}

func testBatchFree(t *testing.T, fx *fixtures, mc, store *pgx.Conn) {
	ctx := context.Background()
	product := fx.product(t, mc, "active", false)
	v := fx.variant(t, product, "active", 0)
	b := batch(t, mc, product, "open", 1, 3)
	a, c := randUUID(), randUUID()
	if _, err := reservePieces(store, a, b, v, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := reservePieces(store, c, b, v, 1); err != nil {
		t.Fatal(err)
	}
	// Freed only inside the order steps, as the stock owner, never by the store itself (opening check 2, S14b).
	if _, err := fx.mig.Exec(ctx, `SET ROLE stock_owner`); err != nil {
		t.Fatalf("act as the stock owner: %v", err)
	}
	var freed int
	err1 := fx.mig.QueryRow(ctx, `SELECT catalog.free_batch_pieces($1::uuid)`, a).Scan(&freed)
	first := freed
	err2 := fx.mig.QueryRow(ctx, `SELECT catalog.free_batch_pieces($1::uuid)`, a).Scan(&freed)
	if _, err := fx.mig.Exec(ctx, `RESET ROLE`); err != nil {
		t.Fatal(err)
	}
	if err1 != nil || first != 2 {
		t.Fatalf("freed %d %v, want 2", first, err1)
	}
	if err2 != nil || freed != 0 {
		t.Errorf("freeing twice freed %d %v, want 0", freed, err2)
	}
	next, err := reservePieces(store, randUUID(), b, v, 2)
	if err != nil || len(next) != 2 || next[0] != 1 || next[1] != 2 {
		t.Errorf("the next shopper should get the freed 1 and 2: %v %v", next, err)
	}
}

func testBatchGuard(t *testing.T, fx *fixtures, mc *pgx.Conn) {
	ctx := context.Background()
	product := fx.product(t, mc, "active", false)
	if _, err := mc.Exec(ctx, `UPDATE catalog.products SET sell_state = 'preorder' WHERE id = $1::uuid`, product); err != nil {
		t.Fatal(err)
	}
	b := batch(t, mc, product, "open", 1, 5)
	for _, s := range []string{"notify", "ready"} {
		_, err := mc.Exec(ctx, `UPDATE catalog.products SET sell_state = $2::text WHERE id = $1::uuid`, product, s)
		wantCode(t, err, "NR043")
	}
	// Other edits of the product still save.
	if _, err := mc.Exec(ctx, `UPDATE catalog.products SET name = name || ' edited' WHERE id = $1::uuid`, product); err != nil {
		t.Errorf("an edit that keeps Pre-order: %v", err)
	}
	// A second open batch for the product is refused.
	_, err := mc.Exec(ctx, `INSERT INTO catalog.batches (product_id, number, pieces, go_ahead, opens_at, closes_at, dispatch_by, state)
		VALUES ($1::uuid, 2, 5, 1, now(), now() + interval '1 day', current_date + 30, 'open')`, product)
	wantCode(t, err, "23505")
	// Once closed, the product can move.
	if _, err := mc.Exec(ctx, `UPDATE catalog.batches SET state = 'closed' WHERE id = $1::uuid`, b); err != nil {
		t.Fatal(err)
	}
	if _, err := mc.Exec(ctx, `UPDATE catalog.products SET sell_state = 'notify' WHERE id = $1::uuid`, product); err != nil {
		t.Errorf("after closing: %v", err)
	}
}

func testBatchArrival(t *testing.T, fx *fixtures, mc *pgx.Conn) {
	ctx := context.Background()
	product := fx.product(t, mc, "active", false)
	v := fx.variant(t, product, "active", 0)
	b := batch(t, mc, product, "open", 1, 10)
	_, err := mc.Exec(ctx, `SELECT catalog.receive_batch_stock($1::uuid, $2::uuid, 5, 'mc:test')`, b, v)
	wantCode(t, err, "NR044")
	if _, err := mc.Exec(ctx, `UPDATE catalog.batches SET state = 'being_made' WHERE id = $1::uuid`, b); err != nil {
		t.Fatal(err)
	}
	var now int
	if err := mc.QueryRow(ctx, `SELECT catalog.receive_batch_stock($1::uuid, $2::uuid, 5, 'mc:test')`, b, v).Scan(&now); err != nil || now != 5 {
		t.Fatalf("stock after arrival %d %v, want 5", now, err)
	}
	var moves int
	var note string
	if err := mc.QueryRow(ctx, `SELECT count(*), max(note) FROM catalog.stock_movements WHERE batch_id = $1::uuid AND variant_id = $2::uuid AND delta = 5`, b, v).Scan(&moves, &note); err != nil || moves != 1 || note != "Batch 01 arrived" {
		t.Errorf("movements %d %q %v, want one named Batch 01 arrived", moves, note, err)
	}
	_, err = mc.Exec(ctx, `SELECT catalog.receive_batch_stock($1::uuid, $2::uuid, 5, 'mc:test')`, b, v)
	wantCode(t, err, "23505")
	if got := onHand(t, mc, v); got != 5 {
		t.Errorf("a refused second arrival changed stock to %d", got)
	}
	other := fx.product(t, mc, "active", false)
	ov := fx.variant(t, other, "active", 0)
	_, err = mc.Exec(ctx, `SELECT catalog.receive_batch_stock($1::uuid, $2::uuid, 5, 'mc:test')`, b, ov)
	wantCode(t, err, "NR003")
}

func testBatchRights(t *testing.T, fx *fixtures, mc, store *pgx.Conn) {
	product := fx.product(t, mc, "active", false)
	v := fx.variant(t, product, "active", 0)
	b := batch(t, mc, product, "open", 1, 5)
	// Numbers come only from the function.
	wantDenied(t, mc, `INSERT INTO catalog.batch_pieces (batch_id, piece_no, variant_id, order_id) VALUES ($1::uuid, 1, $2::uuid, $3::uuid)`, b, v, randUUID())
	wantDenied(t, mc, `SELECT catalog.reserve_batch_pieces($1::uuid, $2::uuid, $3::uuid, 1)`, randUUID(), b, v)
	wantDenied(t, mc, `UPDATE catalog.batch_pieces SET piece_no = piece_no WHERE batch_id = $1::uuid`, b)
	wantDenied(t, mc, `DELETE FROM catalog.batch_pieces WHERE batch_id = $1::uuid`, b)
	// The store sees the view, never the tables with the maker and cost.
	wantDenied(t, store, `SELECT maker_name FROM catalog.batches LIMIT 1`)
	wantDenied(t, store, `SELECT order_id FROM catalog.batch_pieces LIMIT 1`)
	wantDenied(t, store, `SELECT catalog.receive_batch_stock($1::uuid, $2::uuid, 1, 'store')`, b, v)
	// A draft product's batch never shows on the store.
	draft := fx.product(t, mc, "draft", false)
	batch(t, mc, draft, "open", 1, 5)
	var n int
	if err := store.QueryRow(context.Background(), `SELECT count(*) FROM catalog_public.batches_v1 WHERE product_id = $1::uuid`, draft).Scan(&n); err != nil || n != 0 {
		t.Errorf("a draft product's batch shows on the store: %d %v", n, err)
	}
}

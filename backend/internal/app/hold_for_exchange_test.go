package app_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

// The exchange hold (Phase 5b1): the new size is held for days, counts against stock like any hold, is held again
// without a second row, lets go through release_stock, and refuses more days than 21.
func TestHoldForExchange(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	ctx := context.Background()
	// As order_owner, the only role allowed to hold and release, as the store's return step runs; the store's own
	// role is refused, so nobody holds stock for weeks by calling it straight.
	env, err := godotenv.Read(filepath.Join("..", "..", "..", "..", "norave-store", "backend", ".env"))
	if err != nil || env["DATABASE_URL"] == "" || env["MIGRATION_DATABASE_URL"] == "" {
		t.Skip("the store's .env is needed to hold stock as the store")
	}
	api, err := pgx.Connect(ctx, env["DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = api.Close(context.Background()) })
	store, err := pgx.Connect(ctx, env["MIGRATION_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })
	if _, err := store.Exec(ctx, `SET ROLE order_owner`); err != nil {
		t.Fatal(err)
	}
	product, variants := c.readyProduct("exh")
	mustCode(t, "publish", c.publishAs(c.owner.b, product, "For the exchange hold"), 200, "")
	e.exec(`UPDATE catalog.variants SET stock_on_hand = 1 WHERE id = $1::uuid`, variants[0])
	if _, err := api.Exec(ctx, `SELECT catalog.hold_for_exchange(uuidv7(), $1::uuid, 1, 14)`, variants[0]); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("the store's own role held stock for days: %v", err)
	}
	a, b := e.queryStr(`SELECT uuidv7()::text`), e.queryStr(`SELECT uuidv7()::text`)
	t.Cleanup(func() {
		_, _ = e.mig.Exec(context.Background(), `DELETE FROM catalog.stock_reservations WHERE order_id IN ($1::uuid, $2::uuid)`, a, b)
	})
	hold := func(order string, days int) (string, error) {
		var id string
		err := store.QueryRow(ctx, `SELECT catalog.hold_for_exchange($1::uuid, $2::uuid, 1, $3)::text`, order, variants[0], days).Scan(&id)
		return id, err
	}

	first, err := hold(a, 14)
	if err != nil {
		t.Fatalf("hold the only piece: %v", err)
	}
	if again, err := hold(a, 14); err != nil || again != first {
		t.Errorf("holding again = %q, %v; want the same hold %q", again, err, first)
	}
	if n := e.queryInt(`SELECT count(*) FROM catalog.stock_reservations WHERE order_id = $1::uuid AND expires_at > now() + interval '13 days'`, a); n != 1 {
		t.Errorf("%d holds lasting 14 days, want 1", n)
	}
	if _, err := hold(b, 14); err == nil || !strings.Contains(err.Error(), "OUT_OF_STOCK") {
		t.Errorf("a second exchange for the only piece = %v, want OUT_OF_STOCK", err)
	}
	var released bool
	if err := store.QueryRow(ctx, `SELECT catalog.release_stock($1::uuid, $2::uuid)`, first, a).Scan(&released); err != nil || !released {
		t.Fatalf("release the hold: %v %v", released, err)
	}
	if _, err := hold(b, 14); err != nil {
		t.Errorf("the piece is free again but the hold was refused: %v", err)
	}
	if _, err := hold(a, 22); err == nil || !strings.Contains(err.Error(), "INVALID_ARGUMENT") {
		t.Errorf("22 days = %v, want INVALID_ARGUMENT", err)
	}
}

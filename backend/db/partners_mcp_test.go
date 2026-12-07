package db

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

// TestPartnerSaveKeepsApps: saving the partner list writes active = true on every kept partner. That must not end
// their connected apps; only becoming or stopping being a partner (or the row moving to someone else) does. All in
// one transaction, rolled back. Only with NORAVE_DB_TESTS=1.
func TestPartnerSaveKeepsApps(t *testing.T) {
	if os.Getenv("NORAVE_DB_TESTS") != "1" {
		t.Skip("set NORAVE_DB_TESTS=1 to run the database tests (they use the shared Neon dev branch)")
	}
	_ = godotenv.Load("../.env")
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	// A team member who is not a partner, made one (not active, so the shares still add up) with an app connected.
	var staff, partner, conn string
	if err := tx.QueryRow(ctx, `SELECT s.id::text FROM admin.staff_users s
	    WHERE NOT EXISTS (SELECT 1 FROM finance.partners p WHERE p.staff_user_id = s.id) LIMIT 1`).Scan(&staff); err != nil {
		t.Fatalf("a member who is not a partner: %v", err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO finance.partners (staff_user_id, name, share_bp, active, position, updated_by_name)
	    VALUES ($1::uuid, 'Test Partner', 0, false, 99, 'Test') RETURNING id::text`, staff).Scan(&partner); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO admin.mcp_connections (staff_id, client_id, app_name, can_change)
	    VALUES ($1::uuid, 'test-client', 'Test App', false) RETURNING id::text`, staff).Scan(&conn); err != nil {
		t.Fatal(err)
	}
	open := func() bool {
		var ended bool
		if err := tx.QueryRow(ctx, `SELECT ended_at IS NOT NULL FROM admin.mcp_connections WHERE id = $1::uuid`, conn).Scan(&ended); err != nil {
			t.Fatal(err)
		}
		return !ended
	}

	// A save that writes the same values, as KeepPartner does for every kept partner.
	if _, err := tx.Exec(ctx, `UPDATE finance.partners SET staff_user_id = staff_user_id, active = active, name = 'Test Partner 2' WHERE id = $1::uuid`, partner); err != nil {
		t.Fatal(err)
	}
	if !open() {
		t.Fatal("saving the partner list unchanged ended their connected app")
	}
	// The row moving off this member: their apps end.
	if _, err := tx.Exec(ctx, `UPDATE finance.partners SET staff_user_id = NULL WHERE id = $1::uuid`, partner); err != nil {
		t.Fatal(err)
	}
	if open() {
		t.Fatal("no longer a partner, but their connected app stayed open")
	}
}

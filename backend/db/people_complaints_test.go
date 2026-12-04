package db

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/people"
)

// TestPersonComplaints (Phase 6c): a person's complaints come back only for a role that may look at complaints; for
// anyone else they are left out (null), never an empty list that hides them. Uses a person who already has
// complaints on the dev database (tickets are never made here). Only with NORAVE_DB_TESTS=1.
func TestPersonComplaints(t *testing.T) {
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
	var id string
	if err := pool.QueryRow(ctx, `SELECT c.id::text FROM commerce.order_tickets t JOIN commerce.orders o ON o.id = t.order_id
	  JOIN commerce.customers c ON c.id = o.customer_id AND c.anonymised_at IS NULL LIMIT 1`).Scan(&id); err != nil {
		t.Skip("no person with a complaint on this database")
	}
	svc := people.NewService(pool, time.Now)
	actor := people.Actor{ID: "00000000-0000-0000-0000-000000000000", Name: "Test"}
	without, err := svc.Get(ctx, actor, people.Sees{}, id)
	if err != nil || without.Complaints != nil {
		t.Fatalf("without support.view: complaints %v, %v", without.Complaints, err)
	}
	with, err := svc.Get(ctx, actor, people.Sees{Complaints: true}, id)
	if err != nil || with.Complaints == nil || len(*with.Complaints) == 0 {
		t.Fatalf("with support.view: complaints %v, %v", with.Complaints, err)
	}
	if c := (*with.Complaints)[0]; c.ID == "" || c.Topic == "" || c.State == "" || c.OrderNumber == "" {
		t.Errorf("a complaint lacks its facts: %+v", c)
	}
}

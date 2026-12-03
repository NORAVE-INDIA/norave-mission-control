package db

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// TestAIBotSeeding: a built-in bot is added once by its key; an unedited bot takes improved built-in words, an
// edited bot keeps its own. Uses a test key and removes it. Only with NORAVE_DB_TESTS=1.
func TestAIBotSeeding(t *testing.T) {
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
	q := dbq.New(pool)
	// Bot keys are lower case letters and underscores: hex digits become letters.
	key := "test_bot_" + strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return 'g' + (r - '0')
		}
		return r
	}, randHex(3))
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM admin.ai_bots WHERE bot_key = $1`, key) })
	hash := func(s string) string {
		var h string
		if err := pool.QueryRow(ctx, `SELECT encode(sha256(convert_to($1::text, 'UTF8')), 'hex')`, s).Scan(&h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	seed := func(prompt string) {
		t.Helper()
		if err := q.SeedAIBot(ctx, dbq.SeedAIBotParams{BotKey: key, Name: "Test", Description: "d", Prompt: prompt, SeedHash: hash(prompt)}); err != nil {
			t.Fatal(err)
		}
	}
	prompt := func() string {
		b, err := q.GetAIBot(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		return b.Prompt
	}
	seed("first words")
	seed("first words") // twice is the same as once
	if prompt() != "first words" {
		t.Fatalf("seeded = %q", prompt())
	}
	seed("better words")
	if prompt() != "better words" {
		t.Errorf("an unedited bot takes the improved words, got %q", prompt())
	}
	if _, err := q.UpdateAIBot(ctx, dbq.UpdateAIBotParams{BotKey: key, Prompt: "the owner's words", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	seed("even better words")
	if prompt() != "the owner's words" {
		t.Errorf("an edited bot keeps its words, got %q", prompt())
	}
}

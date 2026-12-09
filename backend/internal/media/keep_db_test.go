package media

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Step 15g: a re-crop keeps the old picture files a campaign email on the store still shows, and deletes the rest.
// Runs with NORAVE_DB_TESTS=1 on the dev database; the email row is written as the store (PEER_DATABASE_URL), named
// with the code test-media-keep, and removed again.
func TestReCropKeepsPicturesOfSentEmails(t *testing.T) {
	_ = godotenv.Load("../../.env")
	if os.Getenv("NORAVE_DB_TESTS") != "1" {
		t.Skip("set NORAVE_DB_TESTS=1 to run against the dev database")
	}
	ctx := context.Background()
	pool, err := db.Open(os.Getenv("DATABASE_URL"), "norave-mc-media-keep-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	store, err := pgx.Connect(ctx, os.Getenv("PEER_DATABASE_URL"))
	if err != nil {
		t.Fatalf("connect as the store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close(ctx) })
	wipe := func() {
		_, _ = store.Exec(ctx, `DELETE FROM commerce.campaign_emails WHERE code = 'test-media-keep'`)
		_, _ = pool.Exec(ctx, `DELETE FROM catalog.media_usages WHERE label = 'test-media-keep'`)
		_, _ = pool.Exec(ctx, `DELETE FROM catalog.media_assets WHERE original_filename = 'test-media-keep.png'`)
	}
	wipe()
	t.Cleanup(wipe)
	const shown = "media/test-keep/v1-0a/16x9/960.webp"
	if _, err := store.Exec(ctx, `INSERT INTO commerce.campaign_emails (id, campaign_id, channel, subject, body, code, image_key)
		VALUES (gen_random_uuid(), gen_random_uuid(), 'offers', 'Kept', 'Body', 'test-media-keep', $1)`, shown); err != nil {
		t.Fatal(err)
	}
	var asset string
	if err := pool.QueryRow(ctx, `INSERT INTO catalog.media_assets (original_filename, declared_type, declared_bytes)
		VALUES ('test-media-keep.png', 'image/png', 1) RETURNING id::text`).Scan(&asset); err != nil {
		t.Fatal(err)
	}
	s := &Service{q: dbq.New(pool)}
	old := []string{"media/test-keep/v1-0a/16x9/640.webp", shown, "media/test-keep/v1-0a/share.jpg"}
	// Not a campaign's thumbnail: only the file an email shows stays.
	got := s.notInEmails(ctx, asset, slices.Clone(old))
	if slices.Contains(got, shown) || len(got) != 2 {
		t.Errorf("deleted %q, want everything but %q", got, shown)
	}
	// A campaign's thumbnail now: every 16:9 file stays, since an email being handed over may name any of them.
	if _, err := pool.Exec(ctx, `INSERT INTO catalog.media_usages (asset_id, entity, entity_id, field, label)
		VALUES ($1::uuid, 'campaign', gen_random_uuid(), 'thumbnail', 'test-media-keep')`, asset); err != nil {
		t.Fatal(err)
	}
	if got := s.notInEmails(ctx, asset, slices.Clone(old)); len(got) != 1 || got[0] != "media/test-keep/v1-0a/share.jpg" {
		t.Errorf("a campaign thumbnail deleted %q", got)
	}
	if got := s.notInEmails(ctx, asset, nil); len(got) != 0 {
		t.Errorf("nothing to delete gave %q", got)
	}
}

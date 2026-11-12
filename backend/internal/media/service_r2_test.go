package media_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/r2"
)

// The service against the real database (Neon dev branch) and the real R2
// buckets. It runs only with NORAVE_DB_TESTS=1 and NORAVE_R2_TESTS=1. Every
// object and row the test creates is removed again, and the last step checks
// that nothing is left in either bucket.

func gated(t *testing.T) config.Config {
	t.Helper()
	_ = godotenv.Load("../../.env")
	if os.Getenv("NORAVE_DB_TESTS") != "1" || os.Getenv("NORAVE_R2_TESTS") != "1" {
		t.Skip("set NORAVE_DB_TESTS=1 and NORAVE_R2_TESTS=1 to run against the dev database and the real R2 buckets")
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.IsDev() || !cfg.MediaConfigured() {
		t.Fatal("needs APP_ENV=development and the R2 settings")
	}
	return cfg
}

func put(t *testing.T, url string, headers map[string]string, body []byte) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode
}

func TestServiceLifecycleOnRealStorage(t *testing.T) {
	cfg := gated(t)
	ctx := context.Background()
	pool, err := db.Open(cfg.DatabaseURL, "norave-mc-media-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	mig, err := pgx.Connect(ctx, os.Getenv("MIGRATION_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mig.Close(ctx) })
	store, err := r2.New(r2.Config{AccountID: cfg.R2AccountID, AccessKeyID: cfg.R2AccessKeyID, SecretAccessKey: cfg.R2SecretAccessKey})
	if err != nil {
		t.Fatal(err)
	}
	set := media.Settings{PublicBucket: cfg.R2Bucket, PrivateBucket: cfg.R2PrivateBucket, PublicBaseURL: cfg.MediaPublicBaseURL}
	svc := media.NewService(pool, store, set, nil)

	raw := make([]byte, 6)
	_, _ = rand.Read(raw)
	run := hex.EncodeToString(raw)
	var actorID string
	if err := mig.QueryRow(ctx, `SELECT uuidv7()::text`).Scan(&actorID); err != nil {
		t.Fatal(err)
	}
	actor := media.Actor{ID: actorID, Name: "test-media-" + run}

	var watched []string // "bucket|key"
	watch := func(bucket, key string) { watched = append(watched, bucket+"|"+key) }
	// Registered first, so it runs last: nothing may be left behind.
	t.Cleanup(func() {
		for _, bk := range watched {
			bucket, key, _ := strings.Cut(bk, "|")
			if _, err := store.Head(ctx, bucket, key); !errors.Is(err, r2.ErrNotFound) {
				t.Errorf("object %s/%s was left behind (%v)", bucket, key, err)
			}
		}
	})
	t.Cleanup(func() {
		rows, err := mig.Query(ctx, `SELECT id::text, COALESCE(share_key, ''), COALESCE(master_key, ''),
			COALESCE((SELECT string_agg(v->>'key', ',') FROM jsonb_array_elements(variants) v), '')
			FROM catalog.media_assets WHERE uploaded_by = $1::uuid`, actorID)
		if err != nil {
			t.Errorf("cleanup: %v", err)
			return
		}
		for rows.Next() {
			var id, share, master, keys string
			if err := rows.Scan(&id, &share, &master, &keys); err != nil {
				t.Errorf("cleanup: %v", err)
				break
			}
			watch(set.PrivateBucket, media.QuarantineKey(id))
			_ = store.Delete(ctx, set.PrivateBucket, media.QuarantineKey(id))
			if master != "" {
				watch(set.PrivateBucket, master)
				_ = store.Delete(ctx, set.PrivateBucket, master)
			}
			for _, k := range append(strings.Split(keys, ","), share) {
				if k != "" {
					watch(set.PublicBucket, k)
					_ = store.Delete(ctx, set.PublicBucket, k)
				}
			}
		}
		rows.Close()
		for _, s := range []string{
			`DELETE FROM catalog.media_usages WHERE asset_id IN (SELECT id FROM catalog.media_assets WHERE uploaded_by = $1::uuid)`,
			`DELETE FROM catalog.media_assets WHERE uploaded_by = $1::uuid`,
		} {
			if _, err := mig.Exec(ctx, s, actorID); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
		if _, err := mig.Exec(ctx, `DELETE FROM admin.audit_log WHERE actor_label = $1`, actor.Name); err != nil {
			t.Errorf("cleanup audit: %v", err)
		}
	})

	img := image.NewNRGBA(image.Rect(0, 0, 1200, 800))
	seed := int(raw[0])
	for y := range 800 {
		for x := range 1200 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x/5 + seed), G: uint8(y/4 + seed*7), B: uint8(seed), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()

	// Announce, then upload with the signed headers.
	ticket, err := svc.CreateUpload(ctx, actor, media.UploadInput{Filename: "service test.png", ContentType: "image/png", SizeBytes: int64(len(data))})
	if err != nil {
		t.Fatal(err)
	}
	watch(set.PrivateBucket, media.QuarantineKey(ticket.ID))
	if code := put(t, ticket.UploadURL, map[string]string{"Content-Type": "image/jpeg"}, data); code < 400 {
		t.Fatalf("R2 must refuse a different content type, got %d", code)
	}
	if code := put(t, ticket.UploadURL, ticket.Headers, data[:len(data)-1]); code < 400 {
		t.Fatalf("R2 must refuse a different length, got %d", code)
	}
	if code := put(t, ticket.UploadURL, ticket.Headers, data); code != http.StatusOK {
		t.Fatalf("signed upload: HTTP %d", code)
	}

	a, err := svc.Confirm(ctx, actor, ticket.ID, "A gradient made by a test")
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if a.Status != "ready" || len(a.Variants) < 10 || a.ShareURL == nil {
		t.Fatalf("asset: %+v", a)
	}
	if _, err := store.Head(ctx, set.PrivateBucket, media.QuarantineKey(ticket.ID)); !errors.Is(err, r2.ErrNotFound) {
		t.Fatalf("quarantine must be empty: %v", err)
	}
	var keys []string
	rows, err := mig.Query(ctx, `SELECT v->>'key' FROM catalog.media_assets, jsonb_array_elements(variants) v WHERE id = $1::uuid`, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		_ = rows.Scan(&k)
		keys = append(keys, k)
	}
	rows.Close()
	if len(keys) != len(a.Variants) {
		t.Fatalf("%d keys for %d variants", len(keys), len(a.Variants))
	}
	for _, k := range keys {
		watch(set.PublicBucket, k)
		info, err := store.Head(ctx, set.PublicBucket, k)
		if err != nil || info.ContentType != "image/webp" {
			t.Fatalf("variant %s: %+v %v", k, info, err)
		}
	}
	// The stored widths are the ones the rules ask for, never above the source.
	for _, v := range a.Variants {
		if v.Width > 1200 || v.Width < 320 || v.URL == "" {
			t.Errorf("variant %+v", v)
		}
	}

	// Cropping moves everything to version 2 and removes version 1.
	crop := process.Crop{X: 0.1667, Y: 0, W: 0.6667, H: 1}
	b, err := svc.Update(ctx, actor, ticket.ID, media.UpdateInput{Crops: map[string]*process.Crop{"1x1": &crop}})
	if err != nil {
		t.Fatalf("crop: %v", err)
	}
	if !strings.Contains(b.Variants[0].URL, "/v2-") {
		t.Fatalf("new variants: %+v", b.Variants[0])
	}
	for _, k := range keys {
		if _, err := store.Head(ctx, set.PublicBucket, k); !errors.Is(err, r2.ErrNotFound) {
			t.Fatalf("version 1 object %s should be gone: %v", k, err)
		}
	}
	// Delete and restore.
	if err := svc.Delete(ctx, actor, ticket.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Restore(ctx, actor, ticket.ID); err != nil {
		t.Fatal(err)
	}
}

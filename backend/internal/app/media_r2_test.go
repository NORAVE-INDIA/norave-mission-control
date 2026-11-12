package app_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/r2"
)

// These tests talk to the real Cloudflare R2 buckets. They run only with
// NORAVE_R2_TESTS=1 and NORAVE_DB_TESTS=1, and every object a run creates is
// deleted again (the last cleanup step checks that nothing is left).

func realStore(t *testing.T) *r2.Client {
	t.Helper()
	if os.Getenv("NORAVE_R2_TESTS") != "1" {
		_ = godotenv.Load("../../.env")
		if os.Getenv("NORAVE_R2_TESTS") != "1" {
			t.Skip("set NORAVE_R2_TESTS=1 (with NORAVE_DB_TESTS=1) to test against the real R2 buckets")
		}
	}
	needDB(t)
	_ = godotenv.Load("../../.env")
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.MediaConfigured() {
		t.Fatal("the R2 settings are missing from the environment")
	}
	c, err := r2.New(r2.Config{AccountID: cfg.R2AccountID, AccessKeyID: cfg.R2AccessKeyID, SecretAccessKey: cfg.R2SecretAccessKey})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// r2Env builds the environment on the real store and arranges for the final
// check that no object of this run is left in either bucket.
func r2Env(t *testing.T) (*env, *r2.Client) {
	store := realStore(t)
	var e *env
	var seen []string // "bucket|key" of everything the test looked at
	t.Cleanup(func() {
		set := mediaSettings(e.cfg, store)
		for _, bk := range seen {
			bucket, key, _ := strings.Cut(bk, "|")
			if _, err := store.Head(context.Background(), bucket, key); !errors.Is(err, r2.ErrNotFound) {
				t.Errorf("object %s/%s was left behind (%v)", bucket, key, err)
			}
		}
		_ = set
	})
	e = newEnvWith(t, store)
	e.r2Seen = &seen
	return e, store
}

func (e *env) watch(bucket, key string) {
	if e.r2Seen != nil {
		*e.r2Seen = append(*e.r2Seen, bucket+"|"+key)
	}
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

func TestR2SignedUploadVariantsAndCrops(t *testing.T) {
	e, store := r2Env(t)
	ed := e.join(auth.RoleEditor)
	set := mediaSettings(e.cfg, store)
	ctx := context.Background()

	data := jpegWithGPS(t, 5, 1500, 1000)
	ticket := ed.b.announce("real hat.jpg", "image/jpeg", len(data))
	if ticket.code != 201 {
		t.Fatalf("announce: %d %s", ticket.code, ticket.body)
	}
	id := ticket.str("id")
	e.watch(set.PrivateBucket, media.QuarantineKey(id))
	url := ticket.str("upload_url")
	headers := map[string]string{"Content-Type": "image/jpeg"}

	// R2 refuses a different type and a different length, because both were signed.
	if code := put(t, url, map[string]string{"Content-Type": "image/png"}, data); code < 400 {
		t.Fatalf("a different content type must be refused, got HTTP %d", code)
	}
	if code := put(t, url, headers, append(append([]byte{}, data...), "extra"...)); code < 400 {
		t.Fatalf("a different length must be refused, got HTTP %d", code)
	}
	if code := put(t, url, headers, data[:len(data)-10]); code < 400 {
		t.Fatalf("a shorter file must be refused, got HTTP %d", code)
	}
	if _, err := store.Head(ctx, set.PrivateBucket, media.QuarantineKey(id)); !errors.Is(err, r2.ErrNotFound) {
		t.Fatalf("refused uploads must store nothing: %v", err)
	}
	if code := put(t, url, headers, data); code != 200 {
		t.Fatalf("the signed upload must work, got HTTP %d", code)
	}
	if info, err := store.Head(ctx, set.PrivateBucket, media.QuarantineKey(id)); err != nil || info.Size != int64(len(data)) || info.ContentType != "image/jpeg" {
		t.Fatalf("quarantine object: %+v %v", info, err)
	}

	r := ed.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": "A real hat"})
	if r.code != 200 || r.str("status") != "ready" {
		t.Fatalf("confirm: %d %s", r.code, r.body)
	}
	if _, err := store.Head(ctx, set.PrivateBucket, media.QuarantineKey(id)); !errors.Is(err, r2.ErrNotFound) {
		t.Fatalf("the quarantine object must be gone after confirm: %v", err)
	}
	keys, share := e.variantKeys(id)
	if len(keys) < 4 || share == "" {
		t.Fatalf("keys %v share %q", keys, share)
	}
	for _, k := range append(keys, share) {
		e.watch(set.PublicBucket, k)
		info, err := store.Head(ctx, set.PublicBucket, k)
		if err != nil || info.Size == 0 {
			t.Fatalf("variant %s is not in %s: %v", k, set.PublicBucket, err)
		}
		want := "image/webp"
		if strings.HasSuffix(k, ".jpg") {
			want = "image/jpeg"
		}
		if info.ContentType != want {
			t.Errorf("%s has type %q, want %q", k, info.ContentType, want)
		}
	}
	// The master is in the private bucket, as a JPEG for a JPEG source, with no metadata.
	master := e.masterKey(id)
	if master != media.MasterKey(id, "jpg") {
		t.Fatalf("master key %q", master)
	}
	e.watch(set.PrivateBucket, master)
	mdata, err := store.Get(ctx, set.PrivateBucket, master, 64<<20)
	if err != nil || !bytes.HasPrefix(mdata, []byte{0xFF, 0xD8}) || bytes.Contains(mdata, []byte("NORAVE-SECRET-CAMERA")) {
		t.Fatalf("master object: %d bytes, %v", len(mdata), err)
	}
	// What a visitor's browser sees from the public address.
	thumb := r.str("thumb_url")
	res, err := http.Get(thumb)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/webp" || res.Header.Get("Cache-Control") != media.CacheControl || !bytes.HasPrefix(body, []byte("RIFF")) {
		t.Fatalf("public GET %s: %d type %q cache %q", thumb, res.StatusCode, res.Header.Get("Content-Type"), res.Header.Get("Cache-Control"))
	}
	if bytes.Contains(body, []byte("NORAVE-SECRET-CAMERA")) {
		t.Fatal("metadata survived")
	}

	// A crop change writes version 2 and removes version 1.
	crop := map[string]any{"x": 0.2, "y": 0, "w": 0.6667, "h": 1}
	if r := ed.b.patch("/v1/media/"+id, map[string]any{"crops": map[string]any{"1x1": crop}}); r.code != 200 {
		t.Fatalf("crop: %d %s", r.code, r.body)
	}
	v2, v2share := e.variantKeys(id)
	for _, k := range append(v2, v2share) {
		e.watch(set.PublicBucket, k)
		if _, err := store.Head(ctx, set.PublicBucket, k); err != nil {
			t.Fatalf("new object %s missing: %v", k, err)
		}
	}
	for _, k := range append(keys, share) {
		if _, err := store.Head(ctx, set.PublicBucket, k); !errors.Is(err, r2.ErrNotFound) {
			t.Fatalf("old object %s should be removed: %v", k, err)
		}
	}
	if _, err := store.Head(ctx, set.PrivateBucket, master); err != nil {
		t.Fatalf("a crop change must keep the master: %v", err)
	}
	// Soft delete leaves the objects alone.
	if r := ed.b.del("/v1/media/" + id); r.code != 204 {
		t.Fatalf("delete: %d", r.code)
	}
	if _, err := store.Head(ctx, set.PublicBucket, v2[0]); err != nil {
		t.Fatalf("a soft delete must keep the files: %v", err)
	}
	if _, err := store.Head(ctx, set.PrivateBucket, master); err != nil {
		t.Fatalf("a soft delete must keep the master: %v", err)
	}
}

func TestR2DisguisedFileIsRefusedAndRemoved(t *testing.T) {
	e, store := r2Env(t)
	ed := e.join(auth.RoleEditor)
	set := mediaSettings(e.cfg, store)

	exe := append([]byte("MZ\x90\x00\x03\x00\x00\x00\x04\x00\x00\x00\xff\xff\x00\x00"), make([]byte, 4096)...)
	exe[0x3c] = 0x80
	copy(exe[0x80:], "PE\x00\x00")
	id := e.upload(ed.b, "totally-a-photo.jpg", "image/jpeg", exe)
	e.watch(set.PrivateBucket, media.QuarantineKey(id))
	r := ed.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": "A photo"})
	if r.code != 415 || r.errCode() != "UNSUPPORTED_TYPE" {
		t.Fatalf("exe: %d %s", r.code, r.body)
	}
	if _, err := store.Head(context.Background(), set.PrivateBucket, media.QuarantineKey(id)); !errors.Is(err, r2.ErrNotFound) {
		t.Fatalf("the refused file must be deleted from quarantine: %v", err)
	}
}

func TestR2CleanupJobRemovesStaleQuarantine(t *testing.T) {
	e, store := r2Env(t)
	ed := e.join(auth.RoleEditor)
	set := mediaSettings(e.cfg, store)

	data := pngBytes(t, 90, 120, 120)
	id := e.upload(ed.b, "stale.png", "image/png", data)
	e.watch(set.PrivateBucket, media.QuarantineKey(id))
	e.exec(`UPDATE catalog.media_assets SET created_at = now() - interval '2 hours' WHERE id = $1::uuid`, id)
	res, err := media.CleanupPending(context.Background(), dbq.New(e.pool), store, set.PrivateBucket, time.Now())
	if err != nil || res.Ended < 1 {
		t.Fatalf("cleanup: %+v %v", res, err)
	}
	if _, err := store.Head(context.Background(), set.PrivateBucket, media.QuarantineKey(id)); !errors.Is(err, r2.ErrNotFound) {
		t.Fatalf("the stale object must be gone: %v", err)
	}
	if got := ed.b.get("/v1/media/" + id); got.str("status") != "failed" {
		t.Fatalf("status: %s", got.body)
	}
}

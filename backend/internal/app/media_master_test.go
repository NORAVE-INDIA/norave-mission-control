package app_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// hookStore is the fake store with a switch that makes every delete fail.
type hookStore struct {
	*memStore
	failDelete atomic.Bool
}

func newHookStore() *hookStore { return &hookStore{memStore: newMemStore()} }

func (h *hookStore) Delete(ctx context.Context, bucket, key string) error {
	if h.failDelete.Load() {
		return errors.New("storage is down")
	}
	return h.memStore.Delete(ctx, bucket, key)
}

func solidPNG(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func isRed(c color.NRGBA) bool { return c.R > 220 && c.G < 50 && c.B < 50 }

// centreOfThumb is the colour at the middle of an image's orig 320 variant.
func (e *env) centreOfThumb(id string) color.NRGBA {
	e.t.Helper()
	ms, _ := fakeOf(e.store)
	keys, _ := e.variantKeys(id)
	for _, k := range keys {
		if strings.HasSuffix(k, "/orig/320.webp") {
			o, ok := ms.object(memPublic, k)
			if !ok {
				e.t.Fatalf("variant %s is missing", k)
			}
			img, _, err := image.Decode(bytes.NewReader(o.data))
			if err != nil {
				e.t.Fatal(err)
			}
			b := img.Bounds()
			return color.NRGBAModel.Convert(img.At(b.Dx()/2, b.Dy()/2)).(color.NRGBA)
		}
	}
	e.t.Fatal("no orig 320 variant")
	return color.NRGBA{}
}

// blockedLocks counts the lock requests waiting right now in the database.
func (e *env) blockedLocks() int {
	e.t.Helper()
	return e.queryInt(`SELECT count(*) FROM pg_locks WHERE NOT granted`)
}

// waitBlocked waits until one more request than before is waiting for a lock.
func (e *env) waitBlocked(before int) {
	e.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for e.blockedLocks() <= before {
		if time.Now().After(deadline) {
			e.t.Fatal("the request never started waiting for the lock")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestMediaMasterIsKeptPerSourceType(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	ms := e.store.(*memStore)

	for _, c := range []struct {
		name, ctype, ext string
		data             []byte
		w, h             int
	}{
		{"a.png", "image/png", "png", pngBytes(t, 1, 900, 600), 900, 600},
		{"b.jpg", "image/jpeg", "jpg", jpegBytes(t, 2, 900, 600), 900, 600},
		{"c.webp", "image/webp", "jpg", webpBytes(t, 3, 900, 600), 900, 600},
		// More than 4096 pixels on the long side is brought down to 4096.
		{"d.png", "image/png", "png", pngBytes(t, 4, 5000, 1000), 4096, 819},
	} {
		id := e.addImage(ed.b, c.name, c.ctype, c.data, "A "+c.name).str("id")
		key := e.masterKey(id)
		if key != "masters/"+id+"."+c.ext {
			t.Fatalf("%s: master key %q", c.name, key)
		}
		o, ok := ms.object(memPrivate, key)
		if !ok {
			t.Fatalf("%s: the master is not in the private bucket", c.name)
		}
		if ms.has(memPublic, key) {
			t.Fatalf("%s: the master must not be in the public bucket", c.name)
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(o.data))
		if err != nil || cfg.Width != c.w || cfg.Height != c.h || (c.ext == "png") != (format == "png") {
			t.Fatalf("%s: master is %dx%d %s (%v), want %dx%d .%s", c.name, cfg.Width, cfg.Height, format, err, c.w, c.h, c.ext)
		}
	}
}

func TestMediaMasterGoesWithAFailedUpload(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	ms := e.store.(*memStore)
	data := pngBytes(t, 7, 300, 300)
	e.addImage(ed.b, "first.png", "image/png", data, "First")
	before := ms.count(memPrivate, "masters/")
	id := e.upload(ed.b, "again.png", "image/png", data)
	if r := ed.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": "Again"}); r.code != 409 {
		t.Fatalf("duplicate: %d %s", r.code, r.body)
	}
	if got := ms.count(memPrivate, "masters/"); got != before {
		t.Fatalf("a refused upload left a master behind (%d masters, was %d)", got, before)
	}
	if e.masterKey(id) != "" {
		t.Fatal("a failed image has no master key")
	}
}

func TestMediaRecutIsCutFromTheMaster(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	ms := e.store.(*memStore)
	id := e.addImage(ed.b, "m.png", "image/png", pngBytes(t, 9, 1600, 800), "Master test").str("id")
	if isRed(e.centreOfThumb(id)) {
		t.Fatal("the test picture must not be red")
	}
	// Swap the stored master for a red picture of the same size. A recut that
	// reads the master turns red, one that reads an old variant does not.
	key := e.masterKey(id)
	if err := ms.Put(context.Background(), memPrivate, key, solidPNG(t, 1600, 800, color.NRGBA{R: 255, A: 255}), "image/png", ""); err != nil {
		t.Fatal(err)
	}
	crop := map[string]any{"x": 0.25, "y": 0, "w": 0.5, "h": 1}
	if r := ed.b.patch("/v1/media/"+id, map[string]any{"crops": map[string]any{"1x1": crop}}); r.code != 200 {
		t.Fatalf("crop: %d %s", r.code, r.body)
	}
	if !isRed(e.centreOfThumb(id)) {
		t.Fatalf("the recut must be cut from the master, got %v", e.centreOfThumb(id))
	}

	// An image made before masters existed has no key and is cut from its largest
	// original variant, which is the red picture the last recut made. A blue
	// master must change nothing, because it is not used.
	e.exec(`UPDATE catalog.media_assets SET master_key = NULL WHERE id = $1::uuid`, id)
	if err := ms.Put(context.Background(), memPrivate, key, solidPNG(t, 1600, 800, color.NRGBA{B: 255, A: 255}), "image/png", ""); err != nil {
		t.Fatal(err)
	}
	if r := ed.b.patch("/v1/media/"+id, map[string]any{"crops": map[string]any{"4x5": map[string]any{"x": 0.3, "y": 0, "w": 0.4, "h": 1}}}); r.code != 200 {
		t.Fatalf("crop without a master: %d %s", r.code, r.body)
	}
	if c := e.centreOfThumb(id); !isRed(c) {
		t.Fatalf("without a master the largest orig variant is the source, got %v", c)
	}

	// Soft delete and restore keep the master.
	if err := e.mig.QueryRow(context.Background(), `UPDATE catalog.media_assets SET master_key = $2 WHERE id = $1::uuid RETURNING 1`, id, key).Scan(new(int)); err != nil {
		t.Fatal(err)
	}
	if r := ed.b.del("/v1/media/" + id); r.code != 204 {
		t.Fatalf("delete: %d", r.code)
	}
	if !ms.has(memPrivate, key) {
		t.Fatal("a soft delete must keep the master")
	}
	if r := ed.b.post("/v1/media/"+id+"/restore", nil); r.code != 200 {
		t.Fatalf("restore: %d", r.code)
	}
	if !ms.has(memPrivate, key) || e.masterKey(id) != key {
		t.Fatal("a restore must keep the master")
	}
}

func TestMediaRecutUsesItsOwnKeysAndKeepsOldOnesUntilCommit(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	ms := e.store.(*memStore)
	id := e.addImage(ed.b, "k.png", "image/png", pngBytes(t, 11, 1600, 800), "Keys").str("id")
	v1, v1share := e.variantKeys(id)
	tag := regexp.MustCompile(`^media/` + id + `/v(\d+)-[0-9a-f]{8}/`)
	if !tag.MatchString(v1[0]) {
		t.Fatalf("the first version's keys carry an attempt tag: %s", v1[0])
	}

	// A second person saves a change between this attempt writing its files and
	// committing. Holding the row lock here makes the attempt wait at the commit.
	ctx := context.Background()
	tx, err := e.mig.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `SELECT 1 FROM catalog.media_assets WHERE id = $1::uuid FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}
	before := e.blockedLocks()
	var wg sync.WaitGroup
	var r *resp
	wg.Add(1)
	go func() {
		defer wg.Done()
		r = ed.b.patch("/v1/media/"+id, map[string]any{"crops": map[string]any{"1x1": map[string]any{"x": 0.25, "y": 0, "w": 0.5, "h": 1}}})
	}()
	e.waitBlocked(before)
	// The attempt has written its files under its own prefix and waits at the lock.
	if n := ms.count(memPublic, "media/"+id+"/v2-"); n == 0 {
		t.Fatal("the attempt should have written its files before taking the lock")
	}
	if _, err := tx.Exec(ctx, `UPDATE catalog.media_assets SET variant_version = variant_version + 1 WHERE id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if r.code != 409 || r.errCode() != "CONFLICT" {
		t.Fatalf("a recut over a newer version must be refused: %d %s", r.code, r.body)
	}
	// Only this attempt's files are gone, and the old version is untouched.
	if n := ms.count(memPublic, "media/"+id+"/v2-"); n != 0 {
		t.Fatalf("%d files of the refused attempt were left behind", n)
	}
	for _, k := range append(v1, v1share) {
		if !ms.has(memPublic, k) {
			t.Errorf("the old file %s must stay until a new version is committed", k)
		}
	}
	if e.queryInt(`SELECT variant_version FROM catalog.media_assets WHERE id = $1::uuid`, id) != 2 {
		t.Fatal("the refused attempt must not change the row")
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'media.updated' AND entity_id = $1`, id) != 0 {
		t.Fatal("a refused attempt must not be audited")
	}
}

func TestMediaRecutOfATrashedImageRemovesItsOwnFiles(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	ms := e.store.(*memStore)
	id := e.addImage(ed.b, "t.png", "image/png", pngBytes(t, 12, 1600, 800), "Trash race").str("id")
	v1, v1share := e.variantKeys(id)
	ctx := context.Background()
	tx, err := e.mig.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `SELECT 1 FROM catalog.media_assets WHERE id = $1::uuid FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}
	before := e.blockedLocks()
	done := make(chan *resp, 1)
	go func() {
		done <- ed.b.patch("/v1/media/"+id, map[string]any{"crops": map[string]any{"1x1": map[string]any{"x": 0.25, "y": 0, "w": 0.5, "h": 1}}})
	}()
	e.waitBlocked(before)
	if _, err := tx.Exec(ctx, `UPDATE catalog.media_assets SET deleted_at = now() WHERE id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if r := <-done; r.code != 404 {
		t.Fatalf("a crop of an image trashed meanwhile: %d %s", r.code, r.body)
	}
	if ms.count(memPublic, "media/"+id+"/v2-") != 0 {
		t.Fatal("the refused attempt left files behind")
	}
	for _, k := range append(v1, v1share) {
		if !ms.has(memPublic, k) {
			t.Errorf("%s must stay", k)
		}
	}
}

func TestMediaCropSaveNeverOverwritesAltText(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	id := e.addImage(ed.b, "alt.png", "image/png", pngBytes(t, 13, 1600, 800), "Original alt").str("id")
	ctx := context.Background()
	tx, err := e.mig.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `SELECT 1 FROM catalog.media_assets WHERE id = $1::uuid FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}
	before := e.blockedLocks()
	done := make(chan *resp, 1)
	go func() {
		// A crop only: it read the alt text "Original alt" before waiting.
		done <- ed.b.patch("/v1/media/"+id, map[string]any{"crops": map[string]any{"1x1": map[string]any{"x": 0.25, "y": 0, "w": 0.5, "h": 1}}})
	}()
	e.waitBlocked(before)
	// Someone edits the alt text while the crop waits (the version stays the same).
	if _, err := tx.Exec(ctx, `UPDATE catalog.media_assets SET alt_text = 'Edited meanwhile' WHERE id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.code != 200 {
		t.Fatalf("crop: %d %s", r.code, r.body)
	}
	if got := r.str("alt_text"); got != "Edited meanwhile" {
		t.Fatalf("the crop save wrote a stale alt text: %q", got)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'media.updated' AND entity_id = $1 AND before->>'alt_text' = 'Edited meanwhile' AND after->>'alt_text' = 'Edited meanwhile'`, id) != 1 {
		t.Fatal("the crop audit must show the alt text that was really there")
	}
}

func TestMediaAltEditAuditsTheLockedValue(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	id := e.addImage(ed.b, "alt2.png", "image/png", pngBytes(t, 14, 800, 800), "Original alt").str("id")
	ctx := context.Background()
	tx, err := e.mig.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `SELECT 1 FROM catalog.media_assets WHERE id = $1::uuid FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}
	before := e.blockedLocks()
	done := make(chan *resp, 1)
	go func() { done <- ed.b.patch("/v1/media/"+id, map[string]any{"alt_text": "Third version"}) }()
	e.waitBlocked(before)
	if _, err := tx.Exec(ctx, `UPDATE catalog.media_assets SET alt_text = 'Second version' WHERE id = $1::uuid`, id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if r := <-done; r.code != 200 || r.str("alt_text") != "Third version" {
		t.Fatalf("alt edit: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'media.updated' AND entity_id = $1 AND before->>'alt_text' = 'Second version' AND after->>'alt_text' = 'Third version'`, id) != 1 {
		t.Fatal("the audit row must show the value that was replaced, read under the lock")
	}
}

func TestMediaUsageAndDeleteRaceInBothOrders(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	ctx := context.Background()
	place := "0190c1a2-0000-7000-8000-0000000000cc"
	use := func(q dbq.DBTX, id string) error {
		return media.Use(ctx, dbq.New(q), media.Usage{AssetID: id, Entity: "product", EntityID: place, Field: "main_image", Label: "Product: Race hat, main image"})
	}

	// A person starts using the image and a delete arrives before they commit:
	// the delete waits, then sees the usage and refuses.
	a := e.addImage(ed.b, "race1.png", "image/png", pngBytes(t, 21, 300, 300), "Race one").str("id")
	tx, err := e.mig.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if err := use(tx, a); err != nil {
		t.Fatal(err)
	}
	before := e.blockedLocks()
	done := make(chan *resp, 1)
	go func() { done <- ed.b.del("/v1/media/" + a) }()
	e.waitBlocked(before)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if r := <-done; r.code != 409 || r.errCode() != "MEDIA_IN_USE" {
		t.Fatalf("the delete must see the usage that committed first: %d %s", r.code, r.body)
	}

	// A delete is running and a person tries to use the image: the use waits,
	// then finds the image trashed and fails. No usage is left on a trashed image.
	b := e.addImage(ed.b, "race2.png", "image/png", pngBytes(t, 22, 300, 300), "Race two").str("id")
	tx2, err := e.mig.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx2.Rollback(ctx) })
	q2 := dbq.New(tx2)
	if _, err := q2.LockMediaAsset(ctx, b); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := q2.SoftDeleteMedia(ctx, dbq.SoftDeleteMediaParams{ID: b, At: &now}); err != nil {
		t.Fatal(err)
	}
	before = e.blockedLocks()
	useDone := make(chan error, 1)
	go func() { useDone <- use(e.pool, b) }()
	e.waitBlocked(before)
	if err := tx2.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-useDone; !errors.Is(err, media.ErrNotUsable) {
		t.Fatalf("using an image trashed in the meantime must fail, got %v", err)
	}
	if e.queryInt(`SELECT count(*) FROM catalog.media_usages WHERE asset_id = $1::uuid`, b) != 0 {
		t.Fatal("a trashed image must not gain a usage")
	}
}

func TestMediaCropTooSmallIsRefused(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	small := e.addImage(ed.b, "s.png", "image/png", pngBytes(t, 31, 1600, 800), "Small").str("id")
	wide := e.addImage(ed.b, "w.png", "image/png", pngBytes(t, 32, 3600, 1000), "Wide").str("id")
	crop := func(id, ratio string, x, y, w, h float64) *resp {
		return ed.b.patch("/v1/media/"+id, map[string]any{"crops": map[string]any{ratio: map[string]any{"x": x, "y": y, "w": w, "h": h}}})
	}
	// Exactly 320 pixels on the long side is the smallest allowed.
	if r := crop(small, "1x1", 0.1, 0.1, 320.0/1600, 320.0/800); r.code != 200 {
		t.Fatalf("a 320 pixel crop must be accepted: %d %s", r.code, r.body)
	}
	version := e.queryInt(`SELECT variant_version FROM catalog.media_assets WHERE id = $1::uuid`, small)
	for name, r := range map[string]*resp{
		"319 pixels":                    crop(small, "1x1", 0.1, 0.1, 319.0/1600, 319.0/800),
		"160 pixels":                    crop(small, "1x1", 0.1, 0.1, 0.1, 0.2),
		"a narrow 4x5 of 80 by 100":     crop(small, "4x5", 0, 0, 80.0/1600, 100.0/800),
		"over 320 but under 10 percent": crop(wide, "16x9", 0.2, 0.2, 0.09, 0.18225),
	} {
		if r.code != http.StatusUnprocessableEntity || r.errCode() != "CROP_TOO_SMALL" {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
	}
	if got := e.queryInt(`SELECT variant_version FROM catalog.media_assets WHERE id = $1::uuid`, small); got != version {
		t.Fatalf("a refused crop changed the version from %d to %d", version, got)
	}
	if e.queryInt(`SELECT variant_version FROM catalog.media_assets WHERE id = $1::uuid`, wide) != 1 {
		t.Fatal("a refused crop must not change the version")
	}
}

func TestMediaDiscardUpload(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	other := e.join(auth.RoleAdmin)
	viewer := e.join(auth.RoleViewer)
	ms := e.store.(*memStore)

	id := e.upload(ed.b, "oops.png", "image/png", pngBytes(t, 41, 200, 200))
	if !ms.has(memPrivate, media.QuarantineKey(id)) {
		t.Fatal("the upload should be in quarantine")
	}
	if r := viewer.b.del("/v1/media/uploads/" + id); r.code != 403 {
		t.Fatalf("viewer: %d", r.code)
	}
	if r := other.b.del("/v1/media/uploads/" + id); r.code != 404 {
		t.Fatalf("someone else's upload must not be found: %d %s", r.code, r.body)
	}
	if ms.has(memPrivate, media.QuarantineKey(id)) == false || ed.b.get("/v1/media/"+id).str("status") != "pending" {
		t.Fatal("a refused discard must change nothing")
	}
	if r := ed.b.del("/v1/media/uploads/not-an-id"); r.code != 404 {
		t.Fatalf("bad id: %d", r.code)
	}
	if r := ed.b.del("/v1/media/uploads/0190c1a2-0000-7000-8000-00000000dead"); r.code != 404 {
		t.Fatalf("unknown id: %d", r.code)
	}
	if r := ed.b.del("/v1/media/uploads/" + id); r.code != 204 {
		t.Fatalf("discard: %d %s", r.code, r.body)
	}
	if ms.has(memPrivate, media.QuarantineKey(id)) {
		t.Fatal("the quarantine file must be deleted")
	}
	if g := ed.b.get("/v1/media/" + id); g.str("status") != "failed" || g.str("failure_reason") != "You removed this upload." {
		t.Fatalf("after discard: %s", g.body)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'media.upload_discarded' AND entity_id = $1 AND actor_id = $2::uuid`, id, ed.id) != 1 {
		t.Fatal("a discard must be audited as media.upload_discarded")
	}
	// Doing it again is fine and is not audited twice.
	if r := ed.b.del("/v1/media/uploads/" + id); r.code != 204 {
		t.Fatalf("second discard: %d", r.code)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'media.upload_discarded' AND entity_id = $1`, id) != 1 {
		t.Fatal("a repeat must not be audited again")
	}
	if r := ed.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": "Late"}); r.code != 422 || r.errCode() != "UPLOAD_FAILED" {
		t.Fatalf("confirming a discarded upload: %d %s", r.code, r.body)
	}
	// An image already in the library is not an upload any more.
	ready := e.addImage(ed.b, "done.png", "image/png", pngBytes(t, 42, 200, 200), "Done").str("id")
	if r := ed.b.del("/v1/media/uploads/" + ready); r.code != 409 || r.errCode() != "NOT_PENDING" {
		t.Fatalf("discarding a ready image: %d %s", r.code, r.body)
	}
	if ed.b.get("/v1/media/"+ready).str("status") != "ready" {
		t.Fatal("a ready image must be untouched")
	}
}

func TestMediaDiscardFreesTheLimit(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	var first string
	for i := range media.MaxPending {
		r := ed.b.announce(fmt.Sprintf("p%d.png", i), "image/png", 100)
		if r.code != 201 {
			t.Fatalf("upload %d: %d %s", i, r.code, r.body)
		}
		if i == 0 {
			first = r.str("id")
		}
	}
	if r := ed.b.announce("more.png", "image/png", 100); r.code != 429 {
		t.Fatalf("over the limit: %d", r.code)
	}
	if r := ed.b.del("/v1/media/uploads/" + first); r.code != 204 {
		t.Fatalf("discard: %d", r.code)
	}
	if r := ed.b.announce("more.png", "image/png", 100); r.code != 201 {
		t.Fatalf("after a discard there is room: %d %s", r.code, r.body)
	}
}

func TestMediaOldPendingUploadsNeverLockAnyoneOut(t *testing.T) {
	hs := newHookStore()
	e := newEnvWith(t, hs)
	ed := e.join(auth.RoleEditor)
	other := e.join(auth.RoleAdmin)

	// The editor has the full allowance of unfinished uploads, all older than an hour.
	// Some have files in quarantine, some never got as far as uploading.
	var withFile []string
	for i := range media.MaxPending {
		if i < 3 {
			withFile = append(withFile, e.upload(ed.b, fmt.Sprintf("old%d.png", i), "image/png", pngBytes(t, 50+i, 100, 100)))
			continue
		}
		if r := ed.b.announce(fmt.Sprintf("old%d.png", i), "image/png", 100); r.code != 201 {
			t.Fatalf("setup %d: %d", i, r.code)
		}
	}
	otherOld := e.upload(other.b, "theirs.png", "image/png", pngBytes(t, 60, 100, 100))
	e.exec(`UPDATE catalog.media_assets SET created_at = now() - interval '61 minutes' WHERE status = 'pending' AND uploaded_by = ANY($1::uuid[])`, []string{ed.id, other.id})

	// Even when storage cannot delete the old files, only recent unfinished uploads count.
	hs.failDelete.Store(true)
	if r := ed.b.announce("new.png", "image/png", 100); r.code != 201 {
		t.Fatalf("old unfinished uploads must not count against the limit: %d %s", r.code, r.body)
	}
	hs.failDelete.Store(false)
	// The failed delete left the old rows pending for a later run; the next upload cleans them up.
	if r := ed.b.announce("newer.png", "image/png", 100); r.code != 201 {
		t.Fatalf("second new upload: %d %s", r.code, r.body)
	}
	if n := e.queryInt(`SELECT count(*) FROM catalog.media_assets WHERE uploaded_by = $1::uuid AND status = 'failed' AND failure_reason = 'The upload was never finished.'`, ed.id); n != media.MaxPending {
		t.Fatalf("%d of the editor's old uploads were ended, want %d", n, media.MaxPending)
	}
	for _, id := range withFile {
		if hs.has(memPrivate, media.QuarantineKey(id)) {
			t.Fatalf("the old quarantine file %s should be gone", id)
		}
	}
	// Only the caller's own uploads are cleaned when they start a new one.
	if got := other.b.get("/v1/media/" + otherOld).str("status"); got != "pending" || !hs.has(memPrivate, media.QuarantineKey(otherOld)) {
		t.Fatalf("someone else's old upload must be left to the job: status %q", got)
	}
}

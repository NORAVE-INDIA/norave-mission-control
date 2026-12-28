package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
)

// Photos saved with less encoder effort are saved again as lighter files: same crops and words, no line in the change
// log, and the old files stay for the published pages and emails that show them.
func TestMediaLightenSavesOlderPhotosAgain(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	ms := e.store.(*memStore)
	ctx := context.Background()
	id := e.addImage(ed.b, "light.png", "image/png", pngBytes(t, 21, 1600, 800), "Lighten test").str("id")
	crop := map[string]any{"x": 0.25, "y": 0, "w": 0.5, "h": 1}
	if r := ed.b.patch("/v1/media/"+id, map[string]any{"crops": map[string]any{"1x1": crop}}); r.code != 200 {
		t.Fatalf("crop: %d %s", r.code, r.body)
	}
	light := func() bool {
		return e.queryInt(`SELECT count(*) FROM catalog.media_assets WHERE id = $1::uuid AND variants @> '[{"effort": 2}]'`, id) == 1
	}
	if !light() {
		t.Fatal("a new photo and a new crop are saved light already")
	}
	e.exec(`UPDATE catalog.media_assets SET variants = (SELECT jsonb_agg(v - 'effort') FROM jsonb_array_elements(variants) v) WHERE id = $1::uuid`, id)
	old, oldShare := e.variantKeys(id)
	state := func() string {
		var out string
		if err := e.mig.QueryRow(ctx, `SELECT crops::text || alt_text || (SELECT count(*) FROM admin.audit_log WHERE entity_id = a.id::text) FROM catalog.media_assets a WHERE id = $1::uuid`, id).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := state()
	// A photo whose master cannot be read is counted and left as it is. It never stops the others.
	broken := e.addImage(ed.b, "broken.png", "image/png", pngBytes(t, 22, 1600, 800), "Lighten test, no master").str("id")
	e.exec(`UPDATE catalog.media_assets SET master_key = 'gone', variants = (SELECT jsonb_agg(v - 'effort') FROM jsonb_array_elements(variants) v) WHERE id = $1::uuid`, broken)
	brokenKeys, _ := e.variantKeys(broken)
	svc := media.NewService(e.pool, e.store, mediaSettings(e.cfg, e.store), nil)

	// No time left: nothing is started.
	if res, err := svc.Lighten(ctx, 0); err != nil || res.Saved != 0 || res.Left == 0 {
		t.Fatalf("a run without time: %+v %v", res, err)
	}
	// Other rows of a shared test database may have no files here, so only this photo is checked, never the counts.
	if res, err := svc.Lighten(ctx, time.Minute); err != nil || res.Failed == 0 {
		t.Fatalf("one photo has no master: %+v %v", res, err)
	}
	if after, _ := e.variantKeys(broken); after[0] != brokenKeys[0] {
		t.Error("a photo that cannot be read keeps the files it has")
	}
	if !light() || state() != before {
		t.Fatalf("saved light %v, crops, words and log before %s after %s", light(), before, state())
	}
	now, _ := e.variantKeys(id)
	for _, k := range append(append(old, oldShare), now...) {
		if !ms.has(memPublic, k) {
			t.Errorf("the file %s must be there", k)
		}
	}
	if now[0] == old[0] {
		t.Error("the lighter files need their own address")
	}
	if _, err := svc.Lighten(ctx, time.Minute); err != nil {
		t.Fatal(err)
	}
	if again, _ := e.variantKeys(id); again[0] != now[0] {
		t.Error("a second run must leave a light photo alone")
	}
	for _, k := range append(old, oldShare) {
		_ = ms.Delete(ctx, memPublic, k)
	}
	// A photo saved before copies kept its own width is saved again too, once.
	e.exec(`UPDATE catalog.media_assets SET variants = (SELECT jsonb_agg(v) FROM jsonb_array_elements(variants) v WHERE (v->>'width')::int < 1600) WHERE id = $1::uuid`, id)
	narrow, _ := e.variantKeys(id)
	if _, err := svc.Lighten(ctx, time.Minute); err != nil {
		t.Fatal(err)
	}
	wide, _ := e.variantKeys(id)
	if len(wide) <= len(narrow) || e.queryInt(`SELECT max((v->>'width')::int) FROM catalog.media_assets a, jsonb_array_elements(a.variants) v WHERE a.id = $1::uuid AND v->>'ratio' = 'orig'`, id) != 1600 {
		t.Errorf("the photo must get a copy at its own width: %v then %v", narrow, wide)
	}
	if _, err := svc.Lighten(ctx, time.Minute); err != nil {
		t.Fatal(err)
	}
	if again, _ := e.variantKeys(id); again[0] != wide[0] {
		t.Error("a photo with its own width must be left alone")
	}
}

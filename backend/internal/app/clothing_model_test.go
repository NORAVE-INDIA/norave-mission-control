package app_test

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// tinyGLB is the smallest self-contained binary glTF the checker takes, made by its maker's name.
func tinyGLB(t *testing.T, author string) []byte {
	t.Helper()
	js, err := json.Marshal(map[string]any{
		"asset":   map[string]any{"version": "2.0", "extras": map[string]any{"author": author + " (https://example.invalid)", "license": "CC-BY-4.0 (http://creativecommons.org/licenses/by/4.0/)"}},
		"meshes":  []any{map[string]any{}},
		"buffers": []any{map[string]any{"byteLength": 8}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	total := 12 + 8 + len(js) + 8 + 8
	out := binary.LittleEndian.AppendUint32(nil, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(js)))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, js...)
	out = binary.LittleEndian.AppendUint32(out, 8)
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	return append(out, make([]byte, 8)...)
}

func railShowOf(r *resp, id string) string {
	items, _ := r.json["clothing"].([]any)
	for _, it := range items {
		if m := it.(map[string]any); m["product_id"] == id {
			s, _ := m["show"].(string)
			return s
		}
	}
	return ""
}

func railModelOf(r *resp, id string) map[string]any {
	items, _ := r.json["clothing"].([]any)
	for _, it := range items {
		m := it.(map[string]any)
		if m["product_id"] == id {
			model, _ := m["model"].(map[string]any)
			return model
		}
	}
	return nil
}

// TestClothingRailModelHTTP covers S6g 3D models: uploaded through a signed link, checked, saved, shown, replaced
// and taken away, with the old files removed and every change audited.
func TestClothingRailModelHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotTrending()
	owner, viewer := e.join(auth.RoleOwner), e.join(auth.RoleViewer)
	set := mediaSettings(e.cfg, e.store)
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM ops.outbox WHERE entity = 'trending' AND created_by = $1::uuid`, owner.id)
	})
	mk := func(name string) string {
		r := owner.b.post("/v1/products", map[string]any{"name": e.prefix + name})
		mustCode(t, "create product", r, 201, "")
		return r.str("id")
	}
	jacket, boot := mk("model jacket"), mk("model boot")
	e.t.Cleanup(func() {
		var key string
		_ = e.mig.QueryRow(context.Background(), `SELECT COALESCE(model_key, '') FROM catalog.clothing_rail WHERE product_id = $1::uuid`, jacket).Scan(&key)
		if key != "" {
			_ = e.store.Delete(context.Background(), set.PublicBucket, key)
		}
		e.exec(`DELETE FROM catalog.clothing_rail WHERE product_id IN ($1::uuid, $2::uuid)`, jacket, boot)
	})
	mustCode(t, "hang the jacket", owner.b.put("/v1/clothing-rail/products", map[string]any{"ids": []string{jacket}}), 204, "")

	start := func(b *browser, id string, size int) *resp {
		return b.post("/v1/clothing-rail/products/"+id+"/model/upload", map[string]any{"size_bytes": size})
	}
	upload := func(data []byte) string {
		tk := start(owner.b, jacket, len(data))
		mustCode(t, "start", tk, 200, "")
		res := e.send(tk, data)
		_ = res.Body.Close()
		return tk.str("upload_id")
	}
	save := func(uploadID string) *resp {
		return owner.b.put("/v1/clothing-rail/products/"+jacket+"/model", map[string]any{"upload_id": uploadID, "filename": "folder/brown jacket.glb"})
	}
	audits := func() int {
		return e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'clothing_rail.model_saved' AND entity_id = $1`, jacket)
	}

	t.Run("refused before any file is taken", func(t *testing.T) {
		if r := start(owner.b, boot, 100); r.code != 409 || r.errCode() != "NOT_ON_CLOTHING_RAIL" {
			t.Errorf("not on the rail: %d %s", r.code, r.body)
		}
		if r := start(viewer.b, jacket, 100); r.code != 403 {
			t.Errorf("viewer: %d", r.code)
		}
		if r := start(owner.b, jacket, 9*1024*1024); r.code != 413 {
			t.Errorf("too big: %d %s", r.code, r.body)
		}
		if r := start(owner.b, jacket, 0); r.code != 400 {
			t.Errorf("empty: %d %s", r.code, r.body)
		}
		if r := save("not-an-upload"); r.code != 400 {
			t.Errorf("bad upload id: %d %s", r.code, r.body)
		}
	})

	t.Run("a broken or linked file is turned away", func(t *testing.T) {
		if r := save(upload([]byte("\x89PNG\r\n\x1a\n this is a photo"))); r.code != 415 {
			t.Errorf("photo: %d %s", r.code, r.body)
		}
		bad := tinyGLB(t, "Ann")
		binary.LittleEndian.PutUint32(bad[8:12], uint32(len(bad)+8))
		if r := save(upload(bad)); r.code != 422 || r.errCode() != "INVALID_MODEL" {
			t.Errorf("broken: %d %s", r.code, r.body)
		}
		if audits() != 0 {
			t.Error("a refused file was audited")
		}
	})

	var first string
	t.Run("saved, shown, audited and the store told", func(t *testing.T) {
		id := upload(tinyGLB(t, "Ann"))
		r := save(id)
		mustCode(t, "save", r, 200, "")
		if r.str("name") != "brown jacket.glb" || r.str("credit") != "3D model by Ann, CC BY 4.0" || !strings.HasSuffix(r.str("url"), ".glb") {
			t.Fatalf("saved: %s", r.body)
		}
		if r := save(id); r.code != 422 || r.errCode() != "UPLOAD_MISSING" {
			t.Errorf("the same upload twice: %d %s", r.code, r.body)
		}
		if audits() != 1 {
			t.Errorf("audit rows: %d", audits())
		}
		tr := owner.b.get("/v1/trending")
		m := railModelOf(tr, jacket)
		if m == nil || m["credit"] != "3D model by Ann, CC BY 4.0" {
			t.Fatalf("trending: %s", tr.body)
		}
		first = strings.TrimPrefix(m["url"].(string), set.PublicBaseURL+"/")
		if _, err := e.store.Head(context.Background(), set.PublicBucket, first); err != nil {
			t.Errorf("model not stored at %s: %v", first, err)
		}
	})

	t.Run("a new model replaces the old file", func(t *testing.T) {
		mustCode(t, "replace", save(upload(tinyGLB(t, "Bea"))), 200, "")
		if _, err := e.store.Head(context.Background(), set.PublicBucket, first); err == nil {
			t.Error("the old model file is still stored")
		}
	})

	show := func(b *browser, id, what string) *resp {
		return b.put("/v1/clothing-rail/products/"+id+"/show", map[string]any{"show": what})
	}
	shows := func() int {
		return e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'clothing_rail.show_changed' AND entity_id = $1`, jacket)
	}

	t.Run("pictures or the model, never both", func(t *testing.T) {
		if got := railShowOf(owner.b.get("/v1/trending"), jacket); got != "model" {
			t.Fatalf("a new model is what the store shows, got %q", got)
		}
		for _, c := range []struct {
			label, what string
			b           *browser
			id          string
			code        int
		}{
			{"both at once", "both", owner.b, jacket, 400},
			{"empty", "", owner.b, jacket, 400},
			{"viewer", "pictures", viewer.b, jacket, 403},
			{"not on the rail", "pictures", owner.b, boot, 409},
		} {
			if r := show(c.b, c.id, c.what); r.code != c.code {
				t.Errorf("%s: %d %s", c.label, r.code, r.body)
			}
		}
		r := show(owner.b, jacket, "pictures")
		mustCode(t, "pictures", r, 200, "")
		if r.str("show") != "pictures" || railShowOf(owner.b.get("/v1/trending"), jacket) != "pictures" {
			t.Fatalf("pictures not chosen: %s", r.body)
		}
		// The model is kept, ready to switch back to, but the store no longer sees it.
		if railModelOf(owner.b.get("/v1/trending"), jacket) == nil {
			t.Error("choosing the pictures threw the model away")
		}
		if n := e.queryInt(`SELECT count(*) FROM catalog.clothing_rail WHERE product_id = $1::uuid AND show = 'pictures' AND model_key IS NOT NULL`, jacket); n != 1 {
			t.Errorf("stored: %d", n)
		}
		mustCode(t, "pictures again changes nothing", show(owner.b, jacket, "pictures"), 200, "")
		mustCode(t, "back to the model", show(owner.b, jacket, "model"), 200, "")
		if shows() != 2 {
			t.Errorf("show audit rows: %d", shows())
		}
	})

	t.Run("taken away", func(t *testing.T) {
		if r := viewer.b.del("/v1/clothing-rail/products/" + jacket + "/model"); r.code != 403 {
			t.Errorf("viewer remove: %d", r.code)
		}
		mustCode(t, "remove", owner.b.del("/v1/clothing-rail/products/"+jacket+"/model"), 204, "")
		if m := railModelOf(owner.b.get("/v1/trending"), jacket); m != nil {
			t.Errorf("still has a model: %v", m)
		}
		if got := railShowOf(owner.b.get("/v1/trending"), jacket); got != "pictures" {
			t.Errorf("without a model the piece shows its pictures, got %q", got)
		}
		if r := show(owner.b, jacket, "model"); r.code != 409 || r.errCode() != "NO_RAIL_MODEL" {
			t.Errorf("model without one: %d %s", r.code, r.body)
		}
		mustCode(t, "remove again changes nothing", owner.b.del("/v1/clothing-rail/products/"+jacket+"/model"), 204, "")
		if audits() != 3 {
			t.Errorf("audit rows: %d", audits())
		}
	})
}

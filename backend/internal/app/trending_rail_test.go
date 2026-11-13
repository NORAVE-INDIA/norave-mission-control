package app_test

import (
	"fmt"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestClothingRailHTTP covers S6g: the clothing rail's own products, their cut-outs and the style toggle.
func TestClothingRailHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotTrending()
	owner, viewer := e.join(auth.RoleOwner), e.join(auth.RoleViewer)
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM ops.outbox WHERE entity = 'trending' AND created_by = $1::uuid`, owner.id)
	})

	mk := func(name string) string {
		r := owner.b.post("/v1/products", map[string]any{"name": e.prefix + name})
		mustCode(t, "create product", r, 201, "")
		return r.str("id")
	}
	hat, belt := mk("rail hat"), mk("rail belt")
	// Registered last, so it runs first: the rail rows go before the media they point at.
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM catalog.clothing_rail WHERE product_id IN ($1::uuid, $2::uuid)`, hat, belt)
	})
	mustCode(t, "hang the hat", owner.b.put("/v1/clothing-rail/products", map[string]any{"ids": []string{hat}}), 204, "")
	mustCode(t, "hang it again changes nothing", owner.b.put("/v1/clothing-rail/products", map[string]any{"ids": []string{hat}}), 204, "")
	if r := viewer.b.put("/v1/clothing-rail/products", map[string]any{"ids": []string{belt}}); r.code != 403 {
		t.Errorf("viewer add: %d", r.code)
	}

	img := func(name string, data []byte) string {
		return e.addImage(owner.b, fmt.Sprintf("%s-%s.png", name, e.run), "image/png", data, "Rail picture").str("id")
	}
	front := img("front", cutoutPNG(t, 1, 700, 1000))
	back := img("back", cutoutPNG(t, 2, 700, 1000))
	small := img("small", cutoutPNG(t, 3, 300, 360))
	solid := img("solid", pngBytes(t, 4, 700, 1000))
	pics := func(id string, body map[string]any) *resp {
		return owner.b.put("/v1/clothing-rail/products/"+id+"/pictures", body)
	}
	auditRows := func(r *resp) int {
		return e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE request_id = $1::text AND action = 'trending.pictures_saved'`, r.header.Get("X-Request-ID"))
	}

	t.Run("pictures are checked before they hang", func(t *testing.T) {
		for _, c := range []struct {
			label string
			body  map[string]any
			code  int
			want  string
		}{
			{"solid background", map[string]any{"front": solid}, 422, "RAIL_PICTURE_NOT_CUT_OUT"},
			{"too small", map[string]any{"front": small}, 422, "RAIL_PICTURE_TOO_SMALL"},
			{"back without front", map[string]any{"back": back}, 400, ""},
			{"unknown hang", map[string]any{"hang": "nail", "front": front}, 400, ""},
		} {
			r := pics(hat, c.body)
			if r.code != c.code || (c.want != "" && r.errCode() != c.want) {
				t.Errorf("%s: %d %s", c.label, r.code, r.body)
			}
		}
		if r := pics(belt, map[string]any{"front": front}); r.code != 409 || r.errCode() != "NOT_ON_CLOTHING_RAIL" {
			t.Errorf("product not on the clothing rail: %d %s", r.code, r.body)
		}
		if r := viewer.b.put("/v1/clothing-rail/products/"+hat+"/pictures", map[string]any{"front": front}); r.code != 403 {
			t.Errorf("viewer: %d", r.code)
		}
	})

	t.Run("saved, used, audited and the store told", func(t *testing.T) {
		r := pics(hat, map[string]any{"hang": "hanger", "front": front, "back": back})
		mustCode(t, "save", r, 200, "")
		if r.str("hang") != "hanger" || r.str("front", "asset_id") != front || r.str("back", "asset_id") != back || r.json["side"] != nil {
			t.Fatalf("saved: %s", r.body)
		}
		if auditRows(r) != 1 {
			t.Error("no audit row")
		}
		if n := e.queryInt(`SELECT count(*) FROM catalog.media_usages WHERE entity_id = $1::uuid AND field LIKE 'rail_%'`, hat); n != 2 {
			t.Errorf("media usages: %d", n)
		}
		again := pics(hat, map[string]any{"hang": "hanger", "front": front, "back": back})
		mustCode(t, "save again", again, 200, "")
		if auditRows(again) != 0 {
			t.Error("saving the same pictures again wrote an audit row")
		}
		if !clothingHas(owner.b.get("/v1/trending"), hat, "hanger") {
			t.Error("the trending page does not show the hat on the clothing rail")
		}
	})

	t.Run("order and taking a piece off", func(t *testing.T) {
		mustCode(t, "hang the belt", owner.b.put("/v1/clothing-rail/products", map[string]any{"ids": []string{belt}}), 204, "")
		ids := clothingIDs(owner.b.get("/v1/trending"))
		hatAt, beltAt := indexOf(ids, hat), indexOf(ids, belt)
		if hatAt < 0 || beltAt != hatAt+1 {
			t.Fatalf("order after adding: %v", ids)
		}
		ids[hatAt], ids[beltAt] = ids[beltAt], ids[hatAt]
		mustCode(t, "reorder", owner.b.put("/v1/clothing-rail/order", map[string]any{"ids": ids}), 204, "")
		if got := clothingIDs(owner.b.get("/v1/trending")); indexOf(got, belt) != hatAt {
			t.Errorf("order not saved: %v", got)
		}
		if r := owner.b.put("/v1/clothing-rail/order", map[string]any{"ids": []string{hat}}); r.code != 409 || r.errCode() != "STALE_ORDER" {
			t.Errorf("stale order: %d %s", r.code, r.body)
		}
		// Taking the hat off frees its cut-outs for the media library.
		mustCode(t, "take the hat off", owner.b.del("/v1/clothing-rail/products/"+hat), 204, "")
		if n := e.queryInt(`SELECT count(*) FROM catalog.media_usages WHERE entity_id = $1::uuid AND field LIKE 'rail_%'`, hat); n != 0 {
			t.Errorf("usages left: %d", n)
		}
		if indexOf(clothingIDs(owner.b.get("/v1/trending")), hat) >= 0 {
			t.Error("the hat is still on the clothing rail")
		}
		mustCode(t, "take it off again changes nothing", owner.b.del("/v1/clothing-rail/products/"+hat), 204, "")
	})

	t.Run("the style toggle", func(t *testing.T) {
		toggle := func(style string) *resp { return owner.b.put("/v1/trending/style", map[string]any{"style": style}) }
		if r := toggle("ladder"); r.code != 400 || r.str("error", "fields", "style") == "" {
			t.Errorf("unknown style: %d %s", r.code, r.body)
		}
		if r := viewer.b.put("/v1/trending/style", map[string]any{"style": "clothing"}); r.code != 403 {
			t.Errorf("viewer toggle: %d", r.code)
		}
		r := toggle("clothing")
		mustCode(t, "to clothing", r, 200, "")
		if r.str("style") != "clothing" || e.queryStr(`SELECT style FROM content_public.trending_rail_v2`) != "clothing" {
			t.Errorf("toggle not saved: %s", r.body)
		}
		mustCode(t, "back to hanging", toggle("hanging"), 200, "")
	})

	t.Run("rail style with the words", func(t *testing.T) {
		save := func(style string) *resp {
			return owner.b.put("/v1/trending/rail", map[string]any{"enabled": true, "eyebrow": "Trending", "heading": "On the rail", "style": style})
		}
		if r := save("ladder"); r.code != 400 || r.str("error", "fields", "style") == "" {
			t.Errorf("unknown style: %d %s", r.code, r.body)
		}
		r := save("clothing")
		mustCode(t, "clothing", r, 200, "")
		if r.str("style") != "clothing" || e.queryStr(`SELECT style FROM content_public.trending_rail_v2`) != "clothing" {
			t.Errorf("style not saved: %s", r.body)
		}
		// A save without a style keeps the one chosen.
		keep := owner.b.put("/v1/trending/rail", map[string]any{"enabled": true, "eyebrow": "Trending", "heading": "On the rail again"})
		mustCode(t, "keep", keep, 200, "")
		if keep.str("style") != "clothing" {
			t.Errorf("style lost: %s", keep.body)
		}
		mustCode(t, "hanging", save("hanging"), 200, "")
	})
}

func clothingIDs(r *resp) []string {
	var out []string
	items, _ := r.json["clothing"].([]any)
	for _, it := range items {
		out = append(out, it.(map[string]any)["product_id"].(string))
	}
	return out
}

func clothingHas(r *resp, id, hang string) bool {
	items, _ := r.json["clothing"].([]any)
	for _, it := range items {
		m := it.(map[string]any)
		if m["product_id"] == id {
			return m["pictures"].(map[string]any)["hang"] == hang
		}
	}
	return false
}

func indexOf(list []string, v string) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return -1
}

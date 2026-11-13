package app_test

import (
	"fmt"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestClothingRailHTTP covers S6g: the rail style switch and the cut-outs each starred product hangs with.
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
	// Registered last, so it runs first: the cut-outs go before the media they point at.
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM catalog.rail_pictures WHERE product_id IN ($1::uuid, $2::uuid)`, hat, belt)
	})
	mustCode(t, "star the hat", owner.b.call("PUT", "/v1/trending/products/"+hat, nil), 204, "")

	img := func(name string, data []byte) string {
		return e.addImage(owner.b, fmt.Sprintf("%s-%s.png", name, e.run), "image/png", data, "Rail picture").str("id")
	}
	front := img("front", cutoutPNG(t, 1, 700, 1000))
	back := img("back", cutoutPNG(t, 2, 700, 1000))
	small := img("small", cutoutPNG(t, 3, 300, 360))
	solid := img("solid", pngBytes(t, 4, 700, 1000))
	pics := func(id string, body map[string]any) *resp {
		return owner.b.put("/v1/trending/products/"+id+"/pictures", body)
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
		if r := pics(belt, map[string]any{"front": front}); r.code != 409 || r.errCode() != "NOT_TRENDING" {
			t.Errorf("unstarred product: %d %s", r.code, r.body)
		}
		if r := viewer.b.put("/v1/trending/products/"+hat+"/pictures", map[string]any{"front": front}); r.code != 403 {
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
		g := owner.b.get("/v1/trending")
		items, _ := g.json["items"].([]any)
		if len(items) == 0 || items[0].(map[string]any)["pictures"].(map[string]any)["hang"] != "hanger" {
			t.Errorf("trending page: %s", g.body)
		}
		// Taking the pictures away frees them for the media library.
		mustCode(t, "clear", pics(hat, map[string]any{"hang": "strap"}), 200, "")
		if n := e.queryInt(`SELECT count(*) FROM catalog.media_usages WHERE entity_id = $1::uuid AND field LIKE 'rail_%'`, hat); n != 0 {
			t.Errorf("usages left: %d", n)
		}
	})

	t.Run("rail style", func(t *testing.T) {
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

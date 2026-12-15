package app_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Phase 18, F2c: photos through an owner's app on the development database, the way Claude Code sends them: an
// upload address, the file PUT to it, finish_upload with the alt text. Then a small photo inline, alt text and crops,
// a look photo fitted to the frame, an upload cancelled, a photo to the bin and back, and a clothing rail 3D model.
func TestMCPPhotosHTTP(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	oa := newMCPApp(e)
	oa.connect(c.owner, true)
	t.Cleanup(func() {
		_, _ = e.mig.Exec(context.Background(), `DELETE FROM catalog.looks WHERE title LIKE $1`, e.prefix+"%")
		_, _ = e.mig.Exec(context.Background(), `DELETE FROM catalog.clothing_rail WHERE product_id IN (SELECT id FROM catalog.products WHERE name LIKE $1)`, e.prefix+"%")
	})

	call := func(tool string, args map[string]any) string {
		t.Helper()
		out, isErr := oa.call(oa.access, tool, args)
		if isErr {
			t.Fatalf("%s: %s", tool, out)
		}
		return out
	}
	yes := func(tool string, args map[string]any, want string) string {
		t.Helper()
		prev := call(tool, args)
		if !strings.Contains(prev, want) || !strings.Contains(prev, "confirm_key") {
			t.Fatalf("%s preview, want %q: %s", tool, want, prev)
		}
		args["confirm_key"] = between(prev, `"confirm_key":"`, `"`)
		return call(tool, args)
	}
	asMap := func(out string) map[string]any {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal([]byte(out), &m); err != nil {
			t.Fatalf("not JSON: %s", out)
		}
		return m
	}
	put := func(ticket map[string]any, data []byte) { // what the person's app does with curl
		t.Helper()
		req, err := http.NewRequest(http.MethodPut, ticket["upload_url"].(string), bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range ticket["headers"].(map[string]any) {
			req.Header.Set(k, v.(string))
		}
		res, err := uploadClient(e.store).Do(req)
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("PUT to the upload address: %v %v", res, err)
		}
		_ = res.Body.Close()
	}

	// By upload address: a model cut out close round the edges, wider than the look frame.
	name := fmt.Sprintf("mcp-rider-%s.png", e.run)
	width := 900 + c.runWidth()
	data := cutoutPNG(t, 93, width, 1500)
	ticket := asMap(call("upload_photo", map[string]any{"filename": name, "content_type": "image/png", "size_bytes": len(data)}))
	put(ticket, data)
	photo := asMap(call("finish_upload", map[string]any{"id": ticket["id"], "alt_text": "A rider in a felt hat, cut out"}))
	id, _ := photo["id"].(string)
	if id != ticket["id"] || photo["alt_text"] != "A rider in a felt hat, cut out" || photo["status"] != "ready" {
		t.Fatalf("finished photo: %v", photo)
	}
	if got := asMap(call("get_media", map[string]any{"q": "mcp-rider-" + e.run})); got["total"] != float64(1) {
		t.Fatalf("the library finds the new photo: %v", got)
	}

	// Alt text and the square crop (as many pixels wide as tall: half the height, 750 pixels), after the yes.
	changed := asMap(yes("update_media", map[string]any{"id": id, "alt_text": "A rider in a felt hat",
		"crops": map[string]any{"1x1": map[string]any{"x": 0.1, "y": 0.1, "w": 750 / float64(width), "h": 0.5}}}, `alt text to \"A rider in a felt hat\"`))
	if changed["alt_text"] != "A rider in a felt hat" || changed["crops"].(map[string]any)["1x1"].(map[string]any)["h"] != 0.5 {
		t.Fatalf("changed photo: %v", changed)
	}

	// The look frame makes a new 2:3 photo and keeps the original.
	fitted := asMap(yes("look_fit", map[string]any{"id": id}, "Make a look photo from "+name))
	if fitted["id"] == id || fitted["id"] == nil {
		t.Fatalf("the fitted photo is a new one: %v", fitted)
	}
	// The lookbook takes it as it is (a fitted photo is 2:3 to the pixel's rounding, for example 999 by 1499).
	yes("save_look", map[string]any{"asset_id": fitted["id"], "title": e.prefix + "mcp fitted look"}, "mcp fitted look")
	if asMap(call("get_media", map[string]any{"id": id}))["deleted_at"] != nil {
		t.Fatal("the original stays")
	}

	// Inline, for an app that cannot send a file; it is finished at once.
	small := pngBytes(t, 94, c.runWidth(), 80)
	inline := asMap(call("upload_photo", map[string]any{"filename": "mcp-inline-" + e.run + ".png", "content_type": "image/png",
		"data_base64": "data:image/png;base64," + base64.StdEncoding.EncodeToString(small), "alt_text": "A leather belt coiled"}))
	if inline["status"] != "ready" || inline["alt_text"] != "A leather belt coiled" {
		t.Fatalf("inline photo: %v", inline)
	}
	if out, isErr := oa.call(oa.access, "upload_photo", map[string]any{"filename": "x.png", "content_type": "image/png", "data_base64": base64.StdEncoding.EncodeToString(small)}); !isErr || !strings.Contains(out, "alt_text") {
		t.Fatalf("an inline photo without alt text is refused: %s", out)
	}

	// An upload not wanted is dropped, and cannot be finished afterwards.
	drop := asMap(call("upload_photo", map[string]any{"filename": "mcp-drop.png", "content_type": "image/png", "size_bytes": 1234}))
	if got := call("finish_upload", map[string]any{"id": drop["id"], "cancel": true}); got != "Done." {
		t.Fatalf("cancel: %s", got)
	}
	if _, isErr := oa.call(oa.access, "finish_upload", map[string]any{"id": drop["id"], "alt_text": "Nothing"}); !isErr {
		t.Fatal("a dropped upload cannot be finished")
	}

	// A photo nobody uses goes to the bin and comes back.
	inID := inline["id"].(string)
	yes("delete", map[string]any{"kind": "photo", "id": inID}, "mcp-inline-"+e.run+".png: it goes to the deleted photos.")
	if !strings.Contains(call("get_media", map[string]any{"trash": true, "q": "mcp-inline-" + e.run}), inID) {
		t.Fatal("the deleted photo is in the bin")
	}
	back := asMap(yes("restore_deleted", map[string]any{"kind": "photo", "id": inID}, "it comes back to the media library."))
	if back["deleted_at"] != nil {
		t.Fatalf("restored photo: %v", back)
	}

	// A product's photos from the library: set, then taken off again.
	hat := c.newProduct("mcp photo hat", "")
	shown := asMap(call("set_product_photos", map[string]any{"id": hat, "photo_ids": []string{id}}))
	if imgs, _ := shown["images"].([]any); len(imgs) != 1 || imgs[0].(map[string]any)["asset_id"] != id {
		t.Fatalf("the product shows the photo: %v", shown["images"])
	}
	if imgs, _ := asMap(call("set_product_photos", map[string]any{"id": hat, "photo_ids": []string{}}))["images"].([]any); len(imgs) != 0 {
		t.Fatalf("the photos are taken off: %v", imgs)
	}

	// A 3D model for a piece on the clothing rail: the same upload address, then the rail takes it.
	coat := c.newProduct("mcp model coat", "")
	yes("update_clothing_rail", map[string]any{"action": "add", "product_ids": []string{coat}}, "to the clothing rail")
	glb := tinyGLB(t, "NORAVÉ test")
	mt := asMap(call("upload_photo", map[string]any{"rail_model_product_id": coat, "size_bytes": len(glb)}))
	put(mt, glb)
	yes("update_clothing_rail", map[string]any{"action": "model", "product_id": coat, "upload_id": mt["upload_id"], "filename": "coat.glb"}, "the 3D model just uploaded")
	rails := c.owner.b.get("/v1/trending")
	if m := railModelOf(rails, coat); m == nil {
		t.Fatalf("the rail shows the model: %s", rails.body)
	}
	yes("update_clothing_rail", map[string]any{"action": "model", "product_id": coat, "upload_id": ""}, "Take the 3D model of")
	if m := railModelOf(c.owner.b.get("/v1/trending"), coat); m != nil {
		t.Fatalf("the model is taken away: %v", m)
	}
}

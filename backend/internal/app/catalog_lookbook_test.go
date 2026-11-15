package app_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// cutoutPNG is a model cut out of the background: see-through margins, a solid figure in the middle.
func cutoutPNG(t *testing.T, seed, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x > w/4 && x < 3*w/4 && y > h/10 {
				img.SetNRGBA(x, y, color.NRGBA{R: uint8((x + seed*37) % 256), G: uint8((y + seed*91) % 256), B: 40, A: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// lookCanvasPNG is a look on the locked look canvas: a 2:3 portrait, see-through, with a figure standing full length
// in the middle from 4% to 96% of the height. The width changes with the run so every upload is a new picture.
func (c *catEnv) lookCanvasPNG(seed int) []byte {
	t := c.e.t
	t.Helper()
	w := 800 + 2*(c.runWidth()/2)
	h := w * 3 / 2
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := h * 4 / 100; y < h*96/100; y++ {
		for x := w * 2 / 5; x < w*3/5; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8((x + seed*37) % 256), G: uint8((y + seed*91) % 256), B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// lookPhoto uploads a photo that passes the look photo check.
func (c *catEnv) lookPhoto(seed int, alt string) string {
	c.e.t.Helper()
	return c.e.addImage(c.editor.b, fmt.Sprintf("lookphoto-%d-%s.png", seed, c.e.run), "image/png", c.lookCanvasPNG(seed), alt).str("id")
}

func (c *catEnv) look(seed int, alt string) string {
	c.e.t.Helper()
	r := c.e.addImage(c.editor.b, fmt.Sprintf("look-%d-%s.png", seed, c.e.run), "image/png", cutoutPNG(c.e.t, seed, c.runWidth()+300, 1300), alt)
	return r.str("id")
}

func lookbookBody(enabled bool, looks ...map[string]any) map[string]any {
	if looks == nil {
		looks = []map[string]any{}
	}
	return map[string]any{"enabled": enabled, "looks": looks}
}

// boolAt reads a boolean at a path of the answer (str only reads text).
func boolAt(r *resp, path ...string) bool {
	var cur any = r.json
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return false
		}
		cur = m[p]
	}
	b, _ := cur.(bool)
	return b
}

// hasReadiness reads the readiness list of a product answer.
func hasReadiness(r *resp, code string) bool {
	for _, it := range r.arr("readiness") {
		if m, ok := it.(map[string]any); ok && m["code"] == code {
			return true
		}
	}
	return false
}

func (c *catEnv) testLookbook(t *testing.T) {
	id := c.newProduct("lookbook hat", c.skuPrefix("LKH"))
	belt := c.newProduct("lookbook belt", c.skuPrefix("LKB"))
	name := c.name("lookbook hat")

	// Pictures that cannot be looks are refused with a reason.
	solid := c.image(41, "A solid photo")
	r := c.editor.b.put("/v1/products/"+id+"/lookbook", lookbookBody(true, map[string]any{"asset_id": solid}))
	mustCode(t, "solid background", r, 422, "LOOK_NOT_CUT_OUT")
	jpg := c.e.addImage(c.editor.b, "look-jpg-"+c.e.run+".jpg", "image/jpeg", jpegBytes(t, 42, c.runWidth(), 96), "A JPEG").str("id")
	r = c.editor.b.put("/v1/products/"+id+"/lookbook", lookbookBody(true, map[string]any{"asset_id": jpg}))
	mustCode(t, "jpeg", r, 422, "LOOK_NOT_PNG")
	small := c.e.addImage(c.editor.b, "look-small-"+c.e.run+".png", "image/png", cutoutPNG(t, 43, c.runWidth(), 300), "A small cut-out").str("id")
	r = c.editor.b.put("/v1/products/"+id+"/lookbook", lookbookBody(true, map[string]any{"asset_id": small}))
	mustCode(t, "too small", r, 422, "LOOK_TOO_SMALL")
	r = c.editor.b.put("/v1/products/"+id+"/lookbook", lookbookBody(true, map[string]any{"asset_id": c.look(44, "x"), "piece_product_ids": []string{"0193b6e0-0000-7000-8000-00000000dead"}}))
	mustCode(t, "unknown piece", r, 422, "PIECE_NOT_FOUND")

	// Two real looks on a draft, the second with the belt as a piece. Saved at once, version unchanged.
	a, b := c.look(45, "Model in the hat, walking"), c.look(46, "Model in the hat and belt")
	r = c.editor.b.put("/v1/products/"+id+"/lookbook", lookbookBody(true,
		map[string]any{"asset_id": a}, map[string]any{"asset_id": b, "piece_product_ids": []string{belt}}))
	mustCode(t, "set looks", c.wrote("lookbook", "product.lookbook_updated", r), 200, "")
	looks := r.arr("lookbook", "looks")
	if !boolAt(r, "lookbook", "enabled") || len(looks) != 2 || looks[0].(map[string]any)["asset_id"] != a || r.num("version") != 1 {
		t.Fatalf("lookbook: %s", r.body)
	}
	pieces := looks[1].(map[string]any)["pieces"].([]any)
	if len(pieces) != 1 || pieces[0].(map[string]any)["name"] != c.name("lookbook belt") {
		t.Fatalf("pieces: %s", r.body)
	}
	if got := c.usages(b); got["look"] != "Product: "+name+", look 2" || len(got) != 1 {
		t.Errorf("usage of look 2: %v", got)
	}
	// One look with the switch on no longer blocks publishing: the per product lookbook is retired.
	r = c.editor.b.put("/v1/products/"+id+"/lookbook", lookbookBody(true, map[string]any{"asset_id": a}))
	mustCode(t, "one look", r, 200, "")
	if hasReadiness(r, "LOOKBOOK_TOO_FEW") {
		t.Errorf("the old lookbook must not block publishing: %s", r.body)
	}
	if got := c.usages(b); len(got) != 0 {
		t.Errorf("a removed look keeps no usage: %v", got)
	}

	// A live product: looks wait in the working copy until published, then the store view shows them.
	live, _ := c.readyProduct("lk")
	mustCode(t, "publish", c.publishAs(c.owner.b, live, ""), 200, "")
	la, lb := c.look(47, "Live look one"), c.look(48, "Live look two")
	r = c.editor.b.put("/v1/products/"+live+"/lookbook", lookbookBody(true, map[string]any{"asset_id": la}, map[string]any{"asset_id": lb}))
	mustCode(t, "live looks", c.wrote("lookbook", "product.lookbook_updated", r), 200, "")
	if !boolAt(r, "has_unpublished_changes") || len(r.arr("lookbook", "looks")) != 2 {
		t.Fatalf("live lookbook goes to the working copy: %s", r.body)
	}
	if n := c.inView("product_looks_v1", "product_id", live); n != 0 {
		t.Fatalf("the store must not see unpublished looks: %d", n)
	}
	if got := c.usages(la); got["draft_look"] == "" || got["look"] != "" {
		t.Errorf("unpublished look usage: %v", got)
	}
	mustCode(t, "publish looks", c.publishAs(c.owner.b, live, "looks"), 200, "")
	if n := c.inView("product_looks_v1", "product_id", live); n != 2 {
		t.Fatalf("published looks in the store view: %d", n)
	}
	if got := c.usages(la); got["look"] == "" || got["draft_look"] != "" {
		t.Errorf("published look usage: %v", got)
	}
	// Switch it off and publish: the view is empty, the looks stay on the product.
	r = c.editor.b.put("/v1/products/"+live+"/lookbook", lookbookBody(false, map[string]any{"asset_id": la}, map[string]any{"asset_id": lb}))
	mustCode(t, "switch off", c.wrote("lookbook", "product.lookbook_updated", r), 200, "")
	mustCode(t, "publish off", c.publishAs(c.owner.b, live, "off"), 200, "")
	if n := c.inView("product_looks_v1", "product_id", live); n != 0 {
		t.Fatalf("switched off looks in the store view: %d", n)
	}
	// Restore the version with the lookbook on, publish, and the store sees it again.
	cur := int(c.product(live).num("version"))
	r = c.admin.b.post("/v1/products/"+live+"/versions/2/restore", map[string]any{"version": cur})
	mustCode(t, "restore", c.wrote("restore", "product.restored", r), 200, "")
	if !boolAt(r, "product", "lookbook", "enabled") || len(r.arr("product", "lookbook", "looks")) != 2 {
		t.Fatalf("restore brings the lookbook back: %s", r.body)
	}
	mustCode(t, "publish restored", c.publishAs(c.owner.b, live, "back"), 200, "")
	if n := c.inView("product_looks_v1", "product_id", live); n != 2 {
		t.Fatalf("restored looks in the store view: %d", n)
	}
}

package app_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// usages reads the media usage labels of an image, by field.
func (c *catEnv) usages(asset string) map[string]string {
	c.e.t.Helper()
	rows, err := c.e.mig.Query(ctxBackground(), `SELECT field, label FROM catalog.media_usages WHERE asset_id = $1::uuid AND entity = 'product' ORDER BY field, label`, asset)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var f, l string
		if err := rows.Scan(&f, &l); err != nil {
			c.e.t.Fatal(err)
		}
		out[f] = l
	}
	return out
}

// runWidth makes the picture width differ from run to run, so a picture left in the shared library by an
// earlier run is never the same file as this run's (the library refuses duplicates).
func (c *catEnv) runWidth() int {
	n, _ := strconv.ParseInt(c.e.run[:3], 16, 32)
	return 64 + int(n%500)
}

func (c *catEnv) image(seed int, alt string) string {
	c.e.t.Helper()
	r := c.e.addImage(c.editor.b, fmt.Sprintf("catalog-%d-%s.png", seed, c.e.run), "image/png", pngBytes(c.e.t, 100+seed, c.runWidth(), 96), alt)
	return r.str("id")
}

func (c *catEnv) testImages(t *testing.T) {
	id := c.newProduct("image hat", "")
	a, b, d := c.image(1, "A felt hat from the front"), c.image(2, "A felt hat from the side"), c.image(3, "A felt hat on a table")

	r := c.editor.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{a, b, d}})
	mustCode(t, "set images", c.wrote("product images", "product.images_updated", r), 200, "")
	imgs := r.arr("images")
	if len(imgs) != 3 || imgs[0].(map[string]any)["asset_id"] != a || imgs[0].(map[string]any)["position"] != float64(0) ||
		imgs[0].(map[string]any)["alt_text"] != "A felt hat from the front" || !strings.HasPrefix(imgs[0].(map[string]any)["thumb_url"].(string), "https://media.test/") ||
		!strings.Contains(imgs[0].(map[string]any)["url_orig_640"].(string), "/orig/") {
		t.Fatalf("images: %s", r.body)
	}
	if r.num("version") != 1 {
		t.Errorf("images must not change the version: %v", r.num("version"))
	}
	name := c.name("image hat")
	if got := c.usages(a); got["main_image"] != "Product: "+name+", main image" || len(got) != 1 {
		t.Errorf("usage of the main image: %v", got)
	}
	if got := c.usages(d); got["gallery_image"] != "Product: "+name+", gallery image 3" {
		t.Errorf("usage of the third image: %v", got)
	}
	// The media screen warns before deleting an image that a product uses.
	asset := c.editor.b.get("/v1/media/" + a)
	us := asset.arr("usages")
	if len(us) != 1 || us[0].(map[string]any)["label"] != "Product: "+name+", main image" {
		t.Errorf("media usages: %s", asset.body)
	}

	// Moving the third image to the front changes the labels.
	r = c.editor.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{d, a}})
	mustCode(t, "reorder", c.wrote("product images", "product.images_updated", r), 200, "")
	if got := c.usages(d); got["main_image"] == "" || got["gallery_image"] != "" {
		t.Errorf("after the move: %v", got)
	}
	if got := c.usages(a); got["gallery_image"] != "Product: "+name+", gallery image 2" || got["main_image"] != "" {
		t.Errorf("after the move, a: %v", got)
	}
	if got := c.usages(b); len(got) != 0 {
		t.Errorf("a removed image keeps no usage: %v", got)
	}
	// A rename rewrites the labels.
	nv := int(c.product(id).num("version"))
	renamed := c.name("image hat renamed")
	mustCode(t, "rename", c.wrote("edit product", "product.updated", c.owner.b.patch("/v1/products/"+id, map[string]any{"version": nv, "name": renamed})), 200, "")
	if got := c.usages(d); got["main_image"] != "Product: "+renamed+", main image" {
		t.Errorf("label after rename: %v", got)
	}

	// Refusals.
	many := make([]string, 11)
	for i := range many {
		many[i] = fmt.Sprintf("00000000-0000-7000-8000-0000000000%02d", i)
	}
	mustCode(t, "11 images", c.editor.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": many}), 422, "TOO_MANY_IMAGES")
	mustCode(t, "twice", c.editor.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{a, a}}), 400, "VALIDATION")
	un := c.editor.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{d, "00000000-0000-7000-8000-000000000001"}})
	mustCode(t, "unknown image", un, 422, "MEDIA_UNUSABLE")
	if un.field("asset_id") != "00000000-0000-7000-8000-000000000001" || un.str("error", "message") != "One of the images is not in the library any more." {
		t.Errorf("unusable body: %s", un.body)
	}
	// The failed save changed nothing.
	if got := c.usages(d); got["main_image"] == "" {
		t.Errorf("a failed save must roll back: %v", got)
	}
	// An image in the trash cannot be added.
	trashed := c.image(4, "A hat in the trash")
	mustCode(t, "trash it", c.editor.b.del("/v1/media/"+trashed), 204, "")
	mustCode(t, "trashed image", c.editor.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{trashed}}), 422, "MEDIA_UNUSABLE")
	mustCode(t, "no key", c.editor.b.put("/v1/products/"+id+"/images", map[string]any{}), 400, "VALIDATION")
	// Zero images is fine.
	r = c.editor.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{}})
	mustCode(t, "no images", c.wrote("product images", "product.images_updated", r), 200, "")
	if len(r.arr("images")) != 0 || len(c.usages(d)) != 0 {
		t.Errorf("all images removed: %s", r.body)
	}
}

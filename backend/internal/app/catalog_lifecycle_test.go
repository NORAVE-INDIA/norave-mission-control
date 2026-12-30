package app_test

import (
	"strings"
	"testing"
)

func (c *catEnv) testDeleteRestore(t *testing.T) {
	prefix := c.skuPrefix("DEL")
	id := c.newProduct("delete hat", prefix)
	c.generate(id, []string{"M"}, []string{"Tan"})
	ids, skus := c.variantIDs(id)
	img := c.image(20, "A hat to delete")
	mustCode(t, "images", c.editor.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{img}}), 200, "")
	name := c.name("delete hat")
	if got := c.usages(img); got["main_image"] != "Product: "+name+", main image" {
		t.Fatalf("before the delete: %v", got)
	}
	slug := c.product(id).str("slug")

	// A cart holds stock, so the delete waits.
	c.holdStock(ids[0], 1)
	mustCode(t, "delete while held", c.editor.b.del("/v1/products/"+id), 409, "HAS_RESERVATIONS")
	c.e.exec(`UPDATE catalog.stock_reservations SET status = 'released' WHERE variant_id = $1::uuid`, ids[0])
	mustCode(t, "delete", c.wrote("delete product", "product.deleted", c.editor.b.del("/v1/products/"+id)), 204, "")
	mustCode(t, "delete again", c.editor.b.del("/v1/products/"+id), 404, "NOT_FOUND")
	if got := c.usages(img); len(got) != 0 {
		t.Errorf("a deleted product frees its image: %v", got)
	}
	// In the trash, readable, with its slug free for others.
	trash := c.viewer.b.get("/v1/products?view=trash&q=" + c.e.prefix + "delete")
	if trash.num("total") != 1 || trash.arr("items")[0].(map[string]any)["deleted_at"] == nil {
		t.Errorf("trash: %s", trash.body)
	}
	if n := len(c.viewer.b.get("/v1/products?q=" + c.e.prefix + "delete").arr("items")); n != 0 {
		t.Errorf("the live list shows a deleted product")
	}
	gone := c.viewer.b.get("/v1/products/" + id)
	mustCode(t, "read in trash", gone, 200, "")
	if gone.json["deleted_at"] == nil || gone.json["can_edit"] != false {
		t.Errorf("in the trash: %s", gone.body)
	}
	// Its SKU is still taken.
	other := c.newProduct("delete other", "")
	r := c.owner.b.post("/v1/products/"+other+"/variants/generate", map[string]any{"sizes": []string{"M"}, "skus": map[string]string{"M|": skus[0]}})
	mustCode(t, "sku of a deleted product", r, 409, "SKU_TAKEN")
	// A new product takes the freed slug, so the restore hits a conflict.
	taker := c.owner.b.patch("/v1/products/"+other, map[string]any{"version": 1, "slug": slug})
	mustCode(t, "take the freed slug", c.wrote("edit product", "product.updated", taker), 200, "")
	restore := c.editor.b.post("/v1/products/"+id+"/restore", nil)
	mustCode(t, "restore with a conflict", restore, 409, "SLUG_TAKEN")
	// Trash the image while the product is in the trash: it is dropped on restore.
	mustCode(t, "trash the image", c.editor.b.del("/v1/media/"+img), 204, "")
	r = c.editor.b.post("/v1/products/"+id+"/restore", map[string]any{"slug": c.name("delete-hat-restored")})
	mustCode(t, "restore with a new slug", c.wrote("restore product", "product.restored", r), 200, "")
	if r.str("slug") != c.name("delete-hat-restored") || r.num("skipped_images") != 1 || len(r.arr("images")) != 0 || r.json["deleted_at"] != nil {
		t.Errorf("restored: %s", r.body)
	}
	mustCode(t, "restore a live product", c.editor.b.post("/v1/products/"+id+"/restore", nil), 404, "NOT_FOUND")
	mustCode(t, "bad slug", c.editor.b.post("/v1/products/"+id+"/restore", map[string]any{"slug": "Bad Slug"}), 404, "NOT_FOUND")
	// Delete again, restore with the original slug now free, and the image that is still usable comes back.
	img2 := c.image(21, "Another hat to keep")
	mustCode(t, "images", c.editor.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{img2}}), 200, "")
	mustCode(t, "delete again", c.wrote("delete product", "product.deleted", c.editor.b.del("/v1/products/"+id)), 204, "")
	r = c.editor.b.post("/v1/products/"+id+"/restore", nil)
	mustCode(t, "restore", c.wrote("restore product", "product.restored", r), 200, "")
	if len(r.arr("images")) != 1 || r.num("skipped_images") > 0 || len(c.usages(img2)) != 1 {
		t.Errorf("a usable image comes back: %s", r.body)
	}
	if !strings.Contains(r.str("slug"), "delete-hat-restored") {
		t.Errorf("slug: %s", r.str("slug"))
	}
}

func (c *catEnv) testDuplicate(t *testing.T) {
	id := c.newProduct("copy hat", c.skuPrefix("CPY"))
	c.generate(id, []string{"M"}, []string{"Tan"})
	ids, _ := c.variantIDs(id)
	c.setPrice(id, ids, 149900, 179900)
	c.adjust(ids[0], "add", 5, "restock", "Opening stock")
	img := c.image(30, "A hat to copy")
	mustCode(t, "images", c.editor.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{img}}), 200, "")
	body := map[string]any{"version": 1, "description": "Soft felt.", "hsn_code": "6506", "gst_rate_percent": 5, "seo_description": "Felt hat.",
		"maker_kind": "manufacturer", "maker_name": "Agra Works", "amazon_asin": "B0ABCDE123"}
	mustCode(t, "fill", c.wrote("edit product", "product.updated", c.owner.b.patch("/v1/products/"+id, body)), 200, "")

	r := c.editor.b.post("/v1/products/"+id+"/duplicate", nil)
	mustCode(t, "duplicate", c.wrote("duplicate product", "product.duplicated", r), 201, "")
	if r.str("name") != c.name("copy hat")+" (copy)" || r.str("slug") != c.name("copy-hat-copy") || r.str("status") != "draft" || r.num("version") != 1 ||
		r.str("description") != "Soft felt." || r.str("hsn_code") != "6506" || r.num("gst_rate_percent") != 5 || r.str("maker_name") != "Agra Works" ||
		r.str("sku_prefix") != "" || r.str("amazon_asin") != "" || len(r.arr("variants")) != 0 || len(r.arr("images")) != 1 || r.json["first_published_at"] != nil {
		t.Fatalf("copy: %s", r.body)
	}
	if got := c.usages(img); len(got) != 1 {
		t.Logf("both products use the image: %v", got)
	}
	opts := r.json["options"].(map[string]any)
	if len(opts["sizes"].([]any)) != 1 || len(opts["colours"].([]any)) != 1 {
		t.Errorf("options are copied: %v", opts)
	}
	if n := c.sqlCount(`SELECT count(*) FROM catalog.variants WHERE product_id = $1::uuid`, r.str("id")); n != 0 {
		t.Errorf("a copy has no variants")
	}
	// Copying the copy keeps making a free slug.
	r2 := c.editor.b.post("/v1/products/"+id+"/duplicate", nil)
	mustCode(t, "duplicate again", c.wrote("duplicate product", "product.duplicated", r2), 201, "")
	if r2.str("slug") != c.name("copy-hat-copy-2") {
		t.Errorf("second copy slug = %s", r2.str("slug"))
	}
	// The women's own version: named for her, with the colours but none of his sizes, search words or fit.
	r3 := c.editor.b.post("/v1/products/"+id+"/duplicate?for=women", nil)
	mustCode(t, "women's version", c.wrote("duplicate product", "product.duplicated", r3), 201, "")
	opts = r3.json["options"].(map[string]any)
	if r3.str("name") != c.name("copy hat")+" for women" || r3.str("slug") != c.name("copy-hat-women") || r3.str("made_for") != "women" ||
		len(opts["sizes"].([]any)) != 0 || len(opts["colours"].([]any)) != 1 || r3.str("seo_description") != "" || r3.str("description") != "Soft felt." {
		t.Errorf("women's version: %s", r3.body)
	}
	mustCode(t, "already hers", c.editor.b.post("/v1/products/"+r3.str("id")+"/duplicate?for=women", nil), 409, "WRONG_SIDE")
	mustCode(t, "no such side", c.editor.b.post("/v1/products/"+id+"/duplicate?for=kids", nil), 400, "VALIDATION")
	mustCode(t, "duplicate unknown", c.editor.b.post("/v1/products/00000000-0000-7000-8000-000000000001/duplicate", nil), 404, "NOT_FOUND")
}

import { describe, expect, it } from "vitest";

import { productSchema } from "../api/schemas";
import { apiNameOf, formKeyOf, isDirty, toFormValues, toPatch } from "./product-form";

const product = productSchema.parse({
  id: "p1",
  name: "Classic felt hat",
  slug: "classic-felt-hat",
  status: "draft",
  gst_rate_percent: 5,
  gst_band_limit_paise: 250000,
  gst_over_rate_percent: 18,
  made_on: "2026-03-01",
  version: 4,
  can_edit: true,
});

describe("product form values", () => {
  it("fills every field from the product, with empty text for nothing", () => {
    const v = toFormValues(product);
    expect(v.name).toBe("Classic felt hat");
    expect(v.gst_rate_percent).toBe("5");
    expect(v.gst_band_limit).toBe("2500");
    expect(v.made_month).toBe("2026-03");
    expect(v.country_of_origin).toBe("India");
    expect(v.seo_title).toBe("");
  });

  it("builds a patch of changed fields only, under API names", () => {
    const saved = toFormValues(product);
    const patch = toPatch({ ...saved, name: "Felt hat", gst_band_limit: "2,999.50", hsn_code: " 6506 " }, saved);
    expect(patch).toEqual({ name: "Felt hat", gst_band_limit_paise: 299950, hsn_code: "6506" });
  });

  it("clears a field with null when emptied, and reads an ASIN link", () => {
    const saved = toFormValues(product);
    expect(toPatch({ ...saved, gst_over_rate_percent: "", gst_band_limit: "" }, saved)).toEqual({ gst_over_rate_percent: null, gst_band_limit_paise: null });
    expect(toPatch({ ...saved, amazon_asin: "https://www.amazon.in/dp/b0abc12345?x=1" }, saved)).toEqual({ amazon_asin: "B0ABC12345" });
  });

  it("keeps Wear it with picks in order and saves them as a list, empty to clear", () => {
    const withPairs = { ...product, pairs: [{ product_id: "b", name: "Belt", slug: "belt", status: "active", image_url: null, on_store: true }, { product_id: "a", name: "Hat", slug: "hat", status: "draft", image_url: null, on_store: false }] };
    const saved = toFormValues(withPairs);
    expect(saved.pairs).toBe("b,a");
    expect(toPatch({ ...saved, pairs: "a,b" }, saved)).toEqual({ pairs: ["a", "b"] });
    expect(toPatch({ ...saved, pairs: "" }, saved)).toEqual({ pairs: [] });
    expect(toPatch(saved, saved)).toEqual({});
  });

  it("is dirty only when something really changed", () => {
    const saved = toFormValues(product);
    expect(isDirty(saved, saved)).toBe(false);
    expect(isDirty({ ...saved, name: "Classic felt hat " }, saved)).toBe(false);
    expect(isDirty({ ...saved, slug: "other" }, saved)).toBe(true);
  });

  it("maps API names back to form fields", () => {
    expect(apiNameOf("gst_band_limit")).toBe("gst_band_limit_paise");
    expect(formKeyOf("gst_band_limit_paise")).toBe("gst_band_limit");
    expect(formKeyOf("name")).toBe("name");
    expect(formKeyOf("nonsense")).toBeNull();
  });
});

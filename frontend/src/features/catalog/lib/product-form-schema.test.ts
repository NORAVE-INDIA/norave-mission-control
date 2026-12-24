import { describe, expect, it } from "vitest";

import { productFormSchema } from "./product-form-schema";
import type { ProductFormValues } from "./product-form";

const BASE: ProductFormValues = {
  name: "Classic felt hat", slug: "classic-felt-hat", description: "", sku_prefix: "", sub_brand_id: "", sell_state: "notify", seo_title: "", seo_description: "",
  hsn_code: "", gst_rate_percent: "", gst_over_rate_percent: "", gst_band_limit: "", amazon_asin: "", country_of_origin: "India",
  maker_kind: "", maker_name: "", maker_address: "", net_quantity_count: "", net_quantity_unit: "", made_month: "", made_kind: "",
  care_name: "", care_phone: "", care_email: "", size_chart_id: "", fit_note: "", made_for: "men", pairs: "",
};
const NOW = new Date(2026, 10, 12);

function problems(over: Partial<ProductFormValues>): Record<string, string> {
  const r = productFormSchema(NOW).safeParse({ ...BASE, ...over });
  if (r.success) return {};
  return Object.fromEntries(r.error.issues.map((i) => [String(i.path[0]), i.message]));
}

describe("product form rules", () => {
  it("accepts a plain draft", () => {
    expect(problems({})).toEqual({});
  });
  it("checks the web address", () => {
    expect(problems({ slug: "Bad Slug" }).slug).toBeDefined();
    expect(problems({ slug: ["a", "b"].join("-" + "-") }).slug).toBeDefined();
    expect(problems({ slug: "a".repeat(121) }).slug).toBeDefined();
  });
  it("holds SEO to 70 and 160 characters, exactly", () => {
    expect(problems({ seo_title: "x".repeat(70) }).seo_title).toBeUndefined();
    expect(problems({ seo_title: "x".repeat(71) }).seo_title).toBeDefined();
    expect(problems({ seo_description: "x".repeat(161) }).seo_description).toBeDefined();
  });
  it("checks HSN, GST rate, ASIN, phone and email", () => {
    expect(problems({ hsn_code: "6506" }).hsn_code).toBeUndefined();
    expect(problems({ hsn_code: "65061" }).hsn_code).toBeDefined();
    expect(problems({ gst_rate_percent: "7" }).gst_rate_percent).toBeDefined();
    expect(problems({ amazon_asin: "B0ABC123" }).amazon_asin).toContain("10 character");
    expect(problems({ care_phone: "98ab5" }).care_phone).toBeDefined();
    expect(problems({ care_phone: "+91 98765 43210" }).care_phone).toBeUndefined();
    expect(problems({ care_email: "nope" }).care_email).toBeDefined();
  });
  it("needs both band fields together, and a base rate", () => {
    expect(problems({ gst_over_rate_percent: "18" }).gst_band_limit).toBeDefined();
    expect(problems({ gst_band_limit: "2500", gst_rate_percent: "5" }).gst_over_rate_percent).toBeDefined();
    expect(problems({ gst_over_rate_percent: "18", gst_band_limit: "2500" }).gst_rate_percent).toBeDefined();
    expect(problems({ gst_rate_percent: "5", gst_over_rate_percent: "18", gst_band_limit: "2500" })).toEqual({});
  });
  it("limits the pack month to January 2000 through next month", () => {
    expect(problems({ made_month: "2026-12" }).made_month).toBeUndefined();
    expect(problems({ made_month: "2027-01" }).made_month).toBeDefined();
    expect(problems({ made_month: "1999-12" }).made_month).toBeDefined();
  });
  it("pairs importer with import", () => {
    expect(problems({ maker_kind: "importer", made_kind: "manufacture" }).made_kind).toBeDefined();
    expect(problems({ maker_kind: "packer", made_kind: "manufacture" })).toEqual({});
  });
});

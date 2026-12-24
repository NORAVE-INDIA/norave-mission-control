import { parseRupees, paiseToInput } from "@/lib/money";

import type { Product } from "../api/schemas";
import { parseAsin } from "./asin";

/**
 * The fields the Save bar saves together: Basics, SEO, Tax and legal, Amazon.
 * Every value is text in the form ("" means empty). FIELDS below is the one list:
 * add a field here, give it an input, and saving, discarding and the unsaved check all follow.
 */
export type ProductFormValues = {
  name: string;
  slug: string;
  description: string;
  sku_prefix: string;
  sub_brand_id: string;
  /** notify, preorder or ready */
  sell_state: string;
  seo_title: string;
  seo_description: string;
  hsn_code: string;
  gst_rate_percent: string;
  gst_over_rate_percent: string;
  /** Rupees as typed. Saved as paise. */
  gst_band_limit: string;
  amazon_asin: string;
  country_of_origin: string;
  maker_kind: string;
  maker_name: string;
  maker_address: string;
  net_quantity_count: string;
  net_quantity_unit: string;
  /** 2026-03 */
  made_month: string;
  made_kind: string;
  care_name: string;
  care_phone: string;
  care_email: string;
  /** The linked size chart's id, "" for none (Phase 4). */
  size_chart_id: string;
  fit_note: string;
  /** men, women or everyone (R4) */
  made_for: string;
  /** Wear it with (U4): the picked products' ids in order, joined by commas, "" for none. */
  pairs: string;
};

export type FieldKey = keyof ProductFormValues;

type Convert = "text" | "required" | "number" | "rupees" | "asin" | "ids";

type Field = {
  /** The name the API uses, when it is not the same. */
  api?: string;
  convert: Convert;
  from: (p: Product) => string;
};

const text = (pick: (p: Product) => string | null | undefined) => (p: Product) => pick(p) ?? "";
const num = (pick: (p: Product) => number | null | undefined) => (p: Product) => {
  const n = pick(p);
  return n === null || n === undefined ? "" : String(n);
};

export const FIELDS: Record<FieldKey, Field> = {
  name: { convert: "required", from: (p) => p.name },
  slug: { convert: "required", from: (p) => p.slug },
  description: { convert: "text", from: text((p) => p.description) },
  sku_prefix: { convert: "text", from: text((p) => p.sku_prefix) },
  sub_brand_id: { convert: "text", from: text((p) => p.sub_brand_id) },
  sell_state: { convert: "required", from: (p) => p.sell_state },
  seo_title: { convert: "text", from: text((p) => p.seo_title) },
  seo_description: { convert: "text", from: text((p) => p.seo_description) },
  hsn_code: { convert: "text", from: text((p) => p.hsn_code) },
  gst_rate_percent: { convert: "number", from: num((p) => p.gst_rate_percent) },
  gst_over_rate_percent: { convert: "number", from: num((p) => p.gst_over_rate_percent) },
  gst_band_limit: { api: "gst_band_limit_paise", convert: "rupees", from: (p) => paiseToInput(p.gst_band_limit_paise) },
  amazon_asin: { convert: "asin", from: text((p) => p.amazon_asin) },
  country_of_origin: { convert: "required", from: (p) => p.country_of_origin ?? "India" },
  maker_kind: { convert: "text", from: text((p) => p.maker_kind) },
  maker_name: { convert: "text", from: text((p) => p.maker_name) },
  maker_address: { convert: "text", from: text((p) => p.maker_address) },
  net_quantity_count: { convert: "number", from: num((p) => p.net_quantity_count) },
  net_quantity_unit: { convert: "text", from: text((p) => p.net_quantity_unit) },
  made_month: { convert: "text", from: (p) => p.made_month ?? p.made_on?.slice(0, 7) ?? "" },
  made_kind: { convert: "text", from: text((p) => p.made_kind) },
  care_name: { convert: "text", from: text((p) => p.care_name) },
  care_phone: { convert: "text", from: text((p) => p.care_phone) },
  care_email: { convert: "text", from: text((p) => p.care_email) },
  size_chart_id: { convert: "text", from: text((p) => p.size_chart_id) },
  fit_note: { convert: "text", from: text((p) => p.fit_note) },
  made_for: { convert: "required", from: (p) => p.made_for },
  pairs: { convert: "ids", from: (p) => (p.pairs ?? []).map((x) => x.product_id).join(",") },
};

export const FIELD_KEYS = Object.keys(FIELDS) as FieldKey[];

/** The form as the server last saved it. */
export function toFormValues(p: Product): ProductFormValues {
  const out = {} as ProductFormValues;
  for (const k of FIELD_KEYS) out[k] = FIELDS[k].from(p);
  return out;
}

/** The API name of a form field, and the other way round, so a server error lands on the right input. */
export function apiNameOf(key: FieldKey): string {
  return FIELDS[key].api ?? key;
}
export function formKeyOf(apiName: string): FieldKey | null {
  return FIELD_KEYS.find((k) => apiNameOf(k) === apiName || k === apiName) ?? null;
}

function convert(kind: Convert, value: string): unknown {
  const v = value.trim();
  if (kind === "required") return v;
  if (kind === "ids") return v === "" ? [] : v.split(",");
  if (v === "") return null;
  if (kind === "number") return Number(v);
  if (kind === "rupees") return parseRupees(v);
  if (kind === "asin") return parseAsin(v) ?? v;
  return v;
}

/** Only the fields that differ from what was saved, under their API names. Empty text clears a field. */
export function toPatch(now: ProductFormValues, saved: ProductFormValues): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const k of FIELD_KEYS) {
    if (now[k].trim() === saved[k].trim()) continue;
    out[apiNameOf(k)] = convert(FIELDS[k].convert, now[k]);
  }
  return out;
}

/** True when anything differs from what was saved. */
export function isDirty(now: ProductFormValues, saved: ProductFormValues): boolean {
  return FIELD_KEYS.some((k) => now[k].trim() !== saved[k].trim());
}

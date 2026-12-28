import { z } from "zod";

/** Every shape the catalog API sends, parsed before anything uses it. Money is whole paise. */

export const stockStateSchema = z.enum(["none", "low", "ok", "no_variants"]);
export const variantStockStateSchema = z.enum(["none", "low", "ok"]);

// ---------- sub brands ----------

export const subBrandSchema = z.object({ id: z.string(), name: z.string(), display_name: z.string(), product_count: z.number().default(0) });
export type SubBrand = z.infer<typeof subBrandSchema>;
export const subBrandListSchema = z.object({ items: z.array(subBrandSchema) });

// ---------- product list ----------

export const productSummarySchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  status: z.string(),
  sub_brand_name: z.string().nullish(),
  image_url: z.string().nullish(),
  variant_count: z.number(),
  price_min_paise: z.number().nullish(),
  price_max_paise: z.number().nullish(),
  on_sale: z.boolean().default(false),
  available_total: z.number(),
  stock_state: stockStateSchema,
  updated_at: z.string(),
  deleted_at: z.string().nullish(),
  /** A live product with edits waiting in its working copy. */
  has_unpublished_changes: z.boolean().default(false),
  /** How it is sold: notify, preorder or ready. */
  sell_state: z.string().default("notify"),
  /** Names of the categories it is in, as the team sees them now. */
  categories: z.array(z.string()).nullish(),
  /** men, women or everyone: the sides of the store it is on. */
  made_for: z.string().default("men"),
});
export type ProductSummary = z.infer<typeof productSummarySchema>;

export const productListSchema = z.object({ items: z.array(productSummarySchema), total: z.number(), page: z.number(), size: z.number() });
export type ProductList = z.infer<typeof productListSchema>;

// ---------- one product ----------

export const priceNowSchema = z.object({
  price_paise: z.number(),
  mrp_paise: z.number(),
  kind: z.enum(["regular", "sale"]),
  starts_at: z.string(),
  ends_at: z.string().nullish(),
});
export type PriceNow = z.infer<typeof priceNowSchema>;

export const nextChangeSchema = z.object({ price_paise: z.number(), kind: z.enum(["regular", "sale"]), starts_at: z.string() });

export const variantSchema = z.object({
  id: z.string(),
  sku: z.string(),
  size: z.string().nullish(),
  colour: z.string().nullish(),
  status: z.enum(["active", "archived"]),
  low_stock_threshold: z.number(),
  stock_on_hand: z.number(),
  reserved: z.number().default(0),
  available: z.number(),
  stock_state: variantStockStateSchema,
  price: priceNowSchema.nullish(),
  next_change: nextChangeSchema.nullish(),
  /** The size's active barcode (S17a), or none yet. */
  barcode: z.object({ code: z.string(), kind: z.string() }).nullish(),
  /** How many barcode stickers this size has had printed (S17c). */
  labels_printed: z.number().default(0),
});
export type Variant = z.infer<typeof variantSchema>;

export const productImageSchema = z.object({
  asset_id: z.string(),
  url_orig_640: z.string().nullish(),
  thumb_url: z.string().nullish(),
  alt_text: z.string(),
  position: z.number(),
});
export type ProductImage = z.infer<typeof productImageSchema>;

/** One look of the runway lookbook: a see-through picture of the model and the pieces worn in it. */
export const lookSchema = z.object({
  asset_id: z.string(),
  url_orig_640: z.string().nullish(),
  thumb_url: z.string().nullish(),
  alt_text: z.string(),
  position: z.number(),
  pieces: z.array(z.object({ id: z.string(), name: z.string() })).default([]),
});
export type Look = z.infer<typeof lookSchema>;

export const lookbookSchema = z.object({ enabled: z.boolean().default(false), looks: z.array(lookSchema).default([]) });
export type Lookbook = z.infer<typeof lookbookSchema>;

/** What the editor sends: the switch and each look's picture with its pieces. */
export type LookbookInput = { enabled: boolean; looks: { asset_id: string; piece_product_ids: string[] }[] };

export const readinessItemSchema = z.object({
  code: z.string(),
  message: z.string(),
  section: z.string(),
  level: z.enum(["required", "warning"]).default("required"),
});
export type ReadinessItem = z.infer<typeof readinessItemSchema>;

/** One Wear it with pick as the editor shows it; on_store is false while the store cannot show it. */
export const pairPickSchema = z.object({ product_id: z.string(), name: z.string(), slug: z.string(), status: z.string(), image_url: z.string().nullish(), on_store: z.boolean() });
export type PairPick = z.infer<typeof pairPickSchema>;

export const productSchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  status: z.string(),
  description: z.string().nullish(),
  sku_prefix: z.string().nullish(),
  sub_brand_id: z.string().nullish(),
  sub_brand: z.object({ id: z.string(), name: z.string(), display_name: z.string().nullish() }).nullish(),
  uses_size: z.boolean().default(false),
  uses_colour: z.boolean().default(false),
  sell_state: z.string().default("notify"),
  first_published_at: z.string().nullish(),
  seo_title: z.string().nullish(),
  seo_description: z.string().nullish(),
  hsn_code: z.string().nullish(),
  gst_rate_percent: z.number().nullish(),
  gst_over_rate_percent: z.number().nullish(),
  gst_band_limit_paise: z.number().nullish(),
  amazon_asin: z.string().nullish(),
  amazon_url: z.string().nullish(),
  country_of_origin: z.string().nullish(),
  maker_kind: z.string().nullish(),
  maker_name: z.string().nullish(),
  maker_address: z.string().nullish(),
  net_quantity_count: z.number().nullish(),
  net_quantity_unit: z.string().nullish(),
  /** "2026-03", or the first of the month as a date; either is read. */
  made_month: z.string().nullish(),
  made_on: z.string().nullish(),
  made_kind: z.string().nullish(),
  care_name: z.string().nullish(),
  care_phone: z.string().nullish(),
  care_email: z.string().nullish(),
  /** The product's facts and questions (Phase 2), shown on the product page and to search engines. */
  details: z.array(z.object({ label: z.string(), value: z.string() })).default([]),
  questions: z.array(z.object({ question: z.string(), answer: z.string() })).default([]),
  /** The linked size chart and the fit line (Phase 4). */
  size_chart_id: z.string().nullish(),
  fit_note: z.string().default(""),
  /** Who it is for (R4): men, women or everyone. */
  made_for: z.string().default("men"),
  /** Wear it with (U4): up to four pieces shown under this one on the store, in order. */
  pairs: z.array(pairPickSchema).default([]),
  images: z.array(productImageSchema).default([]),
  lookbook: lookbookSchema.default({ enabled: false, looks: [] }),
  options: z.object({ sizes: z.array(z.string()).default([]), colours: z.array(z.string()).default([]) }).default({ sizes: [], colours: [] }),
  variants: z.array(variantSchema).default([]),
  collections: z.array(z.object({ id: z.string(), name: z.string() })).default([]),
  slug_history: z.array(z.object({ old_slug: z.string(), created_at: z.string() })).default([]),
  readiness: z.array(readinessItemSchema).default([]),
  version: z.number(),
  can_edit: z.boolean().default(false),
  /** Publishing. A live product with no versions yet counts as version 0. */
  published_version: z.number().default(0),
  published_at: z.string().nullish(),
  has_unpublished_changes: z.boolean().default(false),
  can_publish: z.boolean().default(false),
  restorable: z.boolean().default(false),
  created_at: z.string().nullish(),
  updated_at: z.string().nullish(),
  deleted_at: z.string().nullish(),
  /** Restore only: images that could not come back, as a count or a list. */
  skipped_images: z.union([z.number(), z.array(z.unknown())]).nullish(),
});
export type Product = z.infer<typeof productSchema>;

/** Variants that were made, how many already existed. The editor reloads the product after, so nothing else is read. */
export const generateResultSchema = z.object({ created: z.array(variantSchema), existing: z.number() });

// ---------- prices ----------

export const priceRowSchema = z.object({
  id: z.string(),
  kind: z.enum(["regular", "sale"]),
  price_paise: z.number(),
  mrp_paise: z.number(),
  starts_at: z.string(),
  ends_at: z.string().nullish(),
  status: z.enum(["scheduled", "current", "ended", "cancelled"]),
  note: z.string().nullish(),
  created_by_name: z.string().nullish(),
  created_at: z.string(),
  cancelled_at: z.string().nullish(),
});
export type PriceRow = z.infer<typeof priceRowSchema>;
export const priceHistorySchema = z.object({ items: z.array(priceRowSchema), total: z.number() });
export const priceCreatedSchema = z.object({ created: z.array(z.unknown()) });

// ---------- stock ----------

export const movementSchema = z.object({
  /** A number on the wire: the stock log row id, not a uuid. */
  id: z.number(),
  delta: z.number(),
  reason: z.enum(["sale", "restock", "return", "adjustment"]),
  actor: z.string(),
  note: z.string().nullish(),
  order_id: z.string().nullish(),
  created_at: z.string(),
});
export type Movement = z.infer<typeof movementSchema>;
export const movementListSchema = z.object({ items: z.array(movementSchema), total: z.number(), stock_on_hand: z.number(), reserved: z.number().default(0), available: z.number() });
export const stockAdjustedSchema = z.object({ stock_on_hand: z.number(), delta: z.number(), reserved: z.number().default(0), available: z.number(), stock_state: variantStockStateSchema });

export const barcodeGivenSchema = z.object({ code: z.string(), kind: z.string() });
export const barcodesGivenSchema = z.object({ given: z.number() });
export const barcodesSavedSchema = z.object({ barcodes: z.array(barcodeGivenSchema) });

/** Who a barcode belongs to (S17b Find). */
export const barcodeLookupSchema = z.object({
  code: z.string(),
  kind: z.string(),
  status: z.enum(["active", "retired"]),
  retired_at: z.string().nullish(),
  replaced_by: z.string().nullish(),
  variant_id: z.string(),
  sku: z.string(),
  size: z.string().nullish(),
  colour: z.string().nullish(),
  variant_status: z.string(),
  product_id: z.string(),
  product_name: z.string(),
  product_deleted: z.boolean(),
});
export type BarcodeLookup = z.infer<typeof barcodeLookupSchema>;


import { z } from "zod";

import { readinessItemSchema, stockStateSchema } from "./schemas";

export const collectionSummarySchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  status: z.string(),
  position: z.number(),
  product_count: z.number().default(0),
  /** Published products in it, the ones a shopper can open. */
  live_count: z.number().default(0),
  cover_thumb_url: z.string().nullish(),
  updated_at: z.string(),
  deleted_at: z.string().nullish(),
  has_unpublished_changes: z.boolean().default(false),
});
export type CollectionSummary = z.infer<typeof collectionSummarySchema>;
export const collectionListSchema = z.object({ items: z.array(collectionSummarySchema) });

export const collectionProductSchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  image_url: z.string().nullish(),
  stock_state: stockStateSchema,
  position: z.number(),
  /** The product's own state: active means a shopper can open it. */
  status: z.string().default("active"),
});
export type CollectionProduct = z.infer<typeof collectionProductSchema>;

export const collectionSchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  status: z.string(),
  description: z.string().nullish(),
  cover: z.object({ asset_id: z.string(), thumb_url: z.string().nullish(), alt_text: z.string().nullish() }).nullish(),
  seo_title: z.string().nullish(),
  seo_description: z.string().nullish(),
  products: z.array(collectionProductSchema).default([]),
  slug_history: z.array(z.object({ old_slug: z.string(), created_at: z.string() })).default([]),
  first_published_at: z.string().nullish(),
  version: z.number(),
  can_edit: z.boolean().nullish(),
  readiness: z.array(readinessItemSchema).default([]),
  published_version: z.number().default(0),
  published_at: z.string().nullish(),
  has_unpublished_changes: z.boolean().default(false),
  can_publish: z.boolean().default(false),
  restorable: z.boolean().default(false),
  created_at: z.string().nullish(),
  updated_at: z.string().nullish(),
  deleted_at: z.string().nullish(),
});
export type Collection = z.infer<typeof collectionSchema>;

/** One category as a product page shows it (E2b): in it now, in it on the store, and whether that waits for a publish. */
export const productCategorySchema = z.object({ id: z.string(), name: z.string(), status: z.string(), in: z.boolean(), on_store: z.boolean(), waiting: z.boolean() });
export type ProductCategory = z.infer<typeof productCategorySchema>;
export const productCategoriesSchema = z.object({ items: z.array(productCategorySchema) });

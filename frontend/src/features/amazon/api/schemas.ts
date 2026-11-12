import { z } from "zod";

/** The shapes the Amazon check answers with (backend internal/amazon). */

export const amazonStateSchema = z.enum(["match", "differs", "not_on_amazon"]);
export type AmazonState = z.infer<typeof amazonStateSchema>;

export const checkSchema = z.object({
  id: z.string(),
  source: z.enum(["report", "api"]),
  file_name: z.string().nullish(),
  status: z.enum(["done", "failed"]),
  listings: z.number(),
  products: z.number(),
  differing: z.number(),
  error: z.string().nullish(),
  created_by_name: z.string(),
  created_at: z.string(),
});
export type AmazonCheck = z.infer<typeof checkSchema>;

export const summarySchema = z.object({
  connected: z.boolean(),
  stale: z.boolean(),
  last_check: checkSchema.nullish(),
  products: z.number(),
  differs: z.number(),
  match: z.number(),
  not_on_amazon: z.number(),
});
export type AmazonSummary = z.infer<typeof summarySchema>;

const labelSchema = z.object({ key: z.string(), label: z.string() });

export const productRowSchema = z.object({
  product_id: z.string(),
  name: z.string(),
  asin: z.string().nullish(),
  state: amazonStateSchema,
  sizes: z.number(),
  differing_sizes: z.number(),
  missing_sizes: z.number(),
  differences: z.array(labelSchema),
});
export type AmazonProductRow = z.infer<typeof productRowSchema>;

export const productListSchema = z.object({ items: z.array(productRowSchema), total: z.number(), page: z.number(), size: z.number() });

export const lineSchema = z.object({
  key: z.string(),
  label: z.string(),
  counts: z.boolean(),
  store: z.string().nullish(),
  amazon: z.string().nullish(),
  differs: z.boolean(),
});
export type AmazonLine = z.infer<typeof lineSchema>;

export const sizeSchema = z.object({
  variant_id: z.string().nullish(),
  sku: z.string(),
  amazon_sku: z.string().default(""),
  size_label: z.string(),
  state: amazonStateSchema,
  lines: z.array(lineSchema),
});
export type AmazonSize = z.infer<typeof sizeSchema>;

export const historyRowSchema = z.object({
  check_id: z.string(),
  source: z.enum(["report", "api"]),
  file_name: z.string().nullish(),
  created_by_name: z.string(),
  created_at: z.string(),
  sizes: z.number(),
  differing_sizes: z.number(),
  missing_sizes: z.number(),
});
export type AmazonHistoryRow = z.infer<typeof historyRowSchema>;

export const productViewSchema = z.object({
  product_id: z.string(),
  name: z.string(),
  check: checkSchema,
  sizes: z.array(sizeSchema),
  history: z.array(historyRowSchema),
});
export type AmazonProductView = z.infer<typeof productViewSchema>;

export const checkListSchema = z.object({ items: z.array(checkSchema), total: z.number(), page: z.number(), size: z.number() });

import { z } from "zod";

/** One image in the library list. */
export const mediaSummarySchema = z.object({
  id: z.string(),
  alt_text: z.string(),
  original_filename: z.string(),
  width: z.number().nullish(),
  height: z.number().nullish(),
  bytes: z.number().nullish(),
  content_type: z.string().nullish(),
  created_at: z.string(),
  uploaded_by_name: z.string().nullish(),
  thumb_url: z.string().nullish(),
  deleted_at: z.string().nullish(),
  usage_count: z.number().default(0),
});
export type MediaSummary = z.infer<typeof mediaSummarySchema>;

export const mediaListSchema = z.object({
  items: z.array(mediaSummarySchema),
  total: z.number(),
  page: z.number(),
  size: z.number(),
});

export type MediaList = z.infer<typeof mediaListSchema>;

export const cropRectSchema = z.object({ x: z.number(), y: z.number(), w: z.number(), h: z.number() });
export type CropRect = z.infer<typeof cropRectSchema>;

export const variantSchema = z.object({
  ratio: z.string(),
  width: z.number(),
  height: z.number().nullish(),
  url: z.string(),
  bytes: z.number().nullish(),
});
export type MediaVariant = z.infer<typeof variantSchema>;

export const usageSchema = z.object({
  entity: z.string(),
  entity_id: z.string(),
  field: z.string(),
  label: z.string(),
});

/** One image with everything the detail sheet shows. */
export const mediaAssetSchema = mediaSummarySchema.extend({
  status: z.string(),
  failure_reason: z.string().nullish(),
  crops: z.record(z.string(), cropRectSchema).nullish(),
  variants: z.array(variantSchema).default([]),
  share_url: z.string().nullish(),
  usages: z.array(usageSchema).default([]),
});
export type MediaAsset = z.infer<typeof mediaAssetSchema>;

export const uploadTicketSchema = z.object({
  id: z.string(),
  upload_url: z.string(),
  headers: z.record(z.string(), z.string()),
  expires_at: z.string(),
});
export type UploadTicket = z.infer<typeof uploadTicketSchema>;

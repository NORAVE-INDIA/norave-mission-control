import { z } from "zod";

import { ApiError } from "@/lib/api/client";

/** Shapes of the publish, version and diff calls, shared by products, collections and the site. */

export const readinessItemSchema = z.object({
  code: z.string(),
  message: z.string(),
  section: z.string(),
  level: z.enum(["required", "warning"]).default("required"),
});
export type ReadinessItem = z.infer<typeof readinessItemSchema>;

/** The list a NOT_READY answer carries in fields.items. An unreadable list comes back empty. */
export function readinessFromError(e: unknown): ReadinessItem[] {
  if (!(e instanceof ApiError) || e.code !== "NOT_READY") return [];
  let raw = e.items;
  if (typeof raw === "string") {
    try {
      raw = JSON.parse(raw);
    } catch {
      return [];
    }
  }
  const parsed = z.array(readinessItemSchema).safeParse(raw);
  return parsed.success ? parsed.data : [];
}

export const versionItemSchema = z.object({
  version: z.number(),
  action: z.string().optional(),
  note: z.string().nullish(),
  published_by_name: z.string(),
  created_at: z.string().nullish(),
  published_at: z.string().nullish(),
  restored_from: z.number().nullish(),
  is_live: z.boolean().default(false),
});
export type VersionItem = z.infer<typeof versionItemSchema>;
export const versionListSchema = z.object({ items: z.array(versionItemSchema), total: z.number() });

export const versionSizes = [10, 20, 50] as const;

/** One picture inside a diff. The server may name the fields either way, both are read. */
export const diffImageSchema = z.object({
  asset_id: z.string(),
  alt_text: z.string().nullish(),
  thumb_url: z.string().nullish(),
});
export type DiffImage = z.infer<typeof diffImageSchema>;

export const DIFF_KINDS = ["text", "number", "list", "image"] as const;
export const diffChangeSchema = z.object({
  field: z.string(),
  label: z.string(),
  kind: z.enum(DIFF_KINDS),
  before: z.unknown().optional(),
  after: z.unknown().optional(),
  images: z
    .object({
      added: z.array(diffImageSchema).nullish(),
      removed: z.array(diffImageSchema).nullish(),
      moved: z.array(diffImageSchema).nullish(),
    })
    .nullish(),
});
export type DiffChange = z.infer<typeof diffChangeSchema>;

export const diffSchema = z.object({
  from_label: z.string(),
  to_label: z.string(),
  changes: z.array(diffChangeSchema),
  unchanged_count: z.number().default(0),
});
export type Diff = z.infer<typeof diffSchema>;

export const restoreResultSchema = z.object({ skipped: z.array(z.object({ field: z.string(), reason: z.string() })).default([]) }).passthrough();
export type RestoreResult = z.infer<typeof restoreResultSchema>;

/** A side of a diff: a version number, the live copy, or the working copy. */
export type DiffSide = number | "live" | "draft";

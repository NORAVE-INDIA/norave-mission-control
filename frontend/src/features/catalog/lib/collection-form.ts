import { z } from "zod";

import { SEO_DESCRIPTION_MAX, SEO_TITLE_MAX } from "@/lib/seo";

import type { Collection } from "../api/collection-schemas";

/** The collection fields the Save bar saves together. Every value is text; "" means empty. */
export type CollectionFormValues = { name: string; slug: string; description: string; seo_title: string; seo_description: string };
export const COLLECTION_FIELDS = ["name", "slug", "description", "seo_title", "seo_description"] as const satisfies readonly (keyof CollectionFormValues)[];
export const COLLECTION_DESCRIPTION_MAX = 2000;

export function toCollectionForm(c: Collection): CollectionFormValues {
  return { name: c.name, slug: c.slug, description: c.description ?? "", seo_title: c.seo_title ?? "", seo_description: c.seo_description ?? "" };
}

/** Only the fields that changed. Name, slug and description are sent as text, the SEO fields clear with null. */
export function toCollectionPatch(now: CollectionFormValues, saved: CollectionFormValues): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const k of COLLECTION_FIELDS) {
    const v = now[k].trim();
    if (v === saved[k].trim()) continue;
    out[k] = k === "seo_title" || k === "seo_description" ? (v === "" ? null : v) : v;
  }
  return out;
}

export function collectionDirty(now: CollectionFormValues, saved: CollectionFormValues): boolean {
  return COLLECTION_FIELDS.some((k) => now[k].trim() !== saved[k].trim());
}

export const collectionFormSchema = z.object({
  name: z.string().trim().min(1, "Give the collection a name.").max(100, "Keep the name to 100 characters."),
  slug: z.string().trim().min(1, "A web address is needed.").max(120, "Keep it to 120 characters.").regex(/^[a-z0-9]+(-[a-z0-9]+)*$/, "Use lower case letters, numbers and single hyphens."),
  description: z.string().max(COLLECTION_DESCRIPTION_MAX, `Keep the description to ${COLLECTION_DESCRIPTION_MAX} characters.`),
  seo_title: z.string().max(SEO_TITLE_MAX, `Keep the title to ${SEO_TITLE_MAX} characters.`),
  seo_description: z.string().max(SEO_DESCRIPTION_MAX, `Keep the description to ${SEO_DESCRIPTION_MAX} characters.`),
}) satisfies z.ZodType<CollectionFormValues, CollectionFormValues>;

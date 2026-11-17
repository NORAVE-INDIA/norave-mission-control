import { z } from "zod";

/** The shapes the leads routes answer with (backend internal/leads). */

export const LEAD_KINDS = [
  { value: "supplier", label: "Maker or supplier" },
  { value: "shop", label: "Shop" },
  { value: "other", label: "Other" },
] as const;

export const LEAD_STATUSES = [
  { value: "new", label: "New" },
  { value: "contacted", label: "Contacted" },
  { value: "replied", label: "Replied" },
  { value: "visiting", label: "Visit planned" },
  { value: "partner", label: "Partner" },
  { value: "not_interested", label: "Not interested" },
] as const;

export type LeadKind = (typeof LEAD_KINDS)[number]["value"];
export type LeadStatus = (typeof LEAD_STATUSES)[number]["value"];

export const leadSchema = z.object({
  id: z.string(),
  kind: z.string(),
  name: z.string(),
  category: z.string().default(""),
  phone: z.string().default(""),
  website: z.string().default(""),
  address: z.string().default(""),
  city: z.string().default(""),
  maps_url: z.string().default(""),
  place_id: z.string().default(""),
  rating: z.number().nullish(),
  reviews: z.number().nullish(),
  source: z.string(),
  status: z.string(),
  notes: z.string().default(""),
  next_follow_up: z.string().default(""),
  created_by_name: z.string().default(""),
  created_at: z.string(),
  updated_at: z.string(),
});
export type Lead = z.infer<typeof leadSchema>;

export const leadListSchema = z.object({ items: z.array(leadSchema), total: z.number(), page: z.number(), size: z.number() });

export const placeSchema = z.object({
  place_id: z.string().default(""),
  name: z.string(),
  category: z.string().default(""),
  phone: z.string().default(""),
  website: z.string().default(""),
  address: z.string().default(""),
  city: z.string().default(""),
  maps_url: z.string().default(""),
  rating: z.number().nullish(),
  reviews: z.number().nullish(),
  saved_id: z.string().nullish(),
});
export type Place = z.infer<typeof placeSchema>;

export const searchResultSchema = z.object({ places: z.array(placeSchema), next_token: z.string().default("") });
export type SearchResult = z.infer<typeof searchResultSchema>;

export const saveResultSchema = z.object({ saved: z.number(), skipped: z.number(), ids: z.array(z.string()).default([]) });
export type SaveResult = z.infer<typeof saveResultSchema>;

export const summarySchema = z.object({
  connected: z.boolean(),
  scraper: z.boolean().default(false),
  total: z.number(),
  by_status: z.record(z.string(), z.number()),
});

/** The Google Maps search running on the Mac, or the last one finished. */
export const scrapeJobSchema = z.object({
  running: z.boolean(),
  queries: z.array(z.string()).default([]),
  depth: z.number().default(2),
  started_at: z.string().nullish(),
  finished_at: z.string().nullish(),
  places: z.array(placeSchema).default([]),
  error: z.string().default(""),
  by: z.string().default(""),
});
export type ScrapeJob = z.infer<typeof scrapeJobSchema>;
export type LeadsSummary = z.infer<typeof summarySchema>;

export type LeadPatch = { kind: string; status: string; notes: string; next_follow_up: string };

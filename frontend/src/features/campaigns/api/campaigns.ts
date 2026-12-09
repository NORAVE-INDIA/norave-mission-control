import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend, noContent } from "@/lib/api/client";
import { formatDay } from "@/lib/format";

/** Campaigns (Phase 15b): a title, what it offers, its dates, its pieces, a 16:9 thumbnail and a written photo prompt. */
export const campaignStates = ["draft", "scheduled", "live", "ended"] as const;
export type CampaignState = (typeof campaignStates)[number];

export const STATE_LABEL: Record<CampaignState, string> = { draft: "Draft", scheduled: "Scheduled", live: "Live", ended: "Ended" };

export const pieceSchema = z.object({
  product_id: z.string(),
  name: z.string(),
  slug: z.string(),
  status: z.string(),
  image_url: z.string().nullable(),
});
export type Piece = z.infer<typeof pieceSchema>;

/** The redeem code a campaign names (15h); its emails and links carry it only while it works. */
export const campaignDiscountSchema = z.object({
  id: z.string(),
  code: z.string(),
  state: z.enum(["on", "off", "ended", "not_started"]),
  works: z.boolean(),
});
export type CampaignDiscount = z.infer<typeof campaignDiscountSchema>;

export const campaignSchema = z.object({
  id: z.string(),
  title: z.string(),
  offer: z.string(),
  code: z.string(),
  starts_on: z.string().nullable(),
  ends_on: z.string().nullable(),
  state: z.enum(campaignStates),
  thumb_asset_id: z.string().nullable(),
  thumb_url: z.string().nullable(),
  thumb_alt: z.string(),
  piece_count: z.number(),
  pieces: z.array(pieceSchema),
  image_prompt: z.string(),
  discount: campaignDiscountSchema.nullable().default(null),
  version: z.number(),
  updated_at: z.string(),
  updated_by: z.string(),
  can_edit: z.boolean(),
});
export type Campaign = z.infer<typeof campaignSchema>;

const listSchema = z.object({ items: z.array(campaignSchema), can_edit: z.boolean() });

const promptResultSchema = z.object({ campaign: campaignSchema, problems: z.array(z.string()) });

export type CampaignInput = {
  title: string;
  offer: string;
  code: string;
  starts_on: string;
  ends_on: string;
  thumb_asset_id: string;
  product_ids: string[];
  discount_id: string;
  version: number;
};

export const campaignKeys = {
  all: ["campaigns"] as const,
  lists: () => [...campaignKeys.all, "list"] as const,
  list: (q: string) => [...campaignKeys.lists(), q] as const,
  details: () => [...campaignKeys.all, "detail"] as const,
  detail: (id: string) => [...campaignKeys.details(), id] as const,
};

const enc = encodeURIComponent;

export function useCampaigns(q: string) {
  return useQuery({
    queryKey: campaignKeys.list(q),
    queryFn: ({ signal }) => apiGet(`/v1/campaigns${q ? `?q=${enc(q)}` : ""}`, listSchema, signal),
    placeholderData: (previous) => previous,
    staleTime: 30_000,
  });
}

/** One campaign with its pieces and prompt; off while no campaign is open. */
export function useCampaign(id: string | null) {
  return useQuery({
    queryKey: campaignKeys.detail(id ?? ""),
    queryFn: ({ signal }) => apiGet(`/v1/campaigns/${enc(id ?? "")}`, campaignSchema, signal),
    enabled: Boolean(id),
  });
}

function keep(qc: ReturnType<typeof useQueryClient>, saved: Campaign) {
  qc.setQueryData(campaignKeys.detail(saved.id), saved);
  void qc.invalidateQueries({ queryKey: campaignKeys.lists() });
}

/** Makes a campaign (no id) or saves the whole sheet over the version it read. */
export function useSaveCampaign() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: CampaignInput & { id?: string }) =>
      id ? apiSend("PUT", `/v1/campaigns/${enc(id)}`, body, campaignSchema) : apiSend("POST", "/v1/campaigns", body, campaignSchema),
    onSuccess: (saved) => keep(qc, saved),
  });
}

export function useDeleteCampaign() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, version }: { id: string; version: number }) => apiSend("DELETE", `/v1/campaigns/${enc(id)}?version=${version}`, undefined, noContent),
    onSuccess: (_, { id }) => {
      qc.removeQueries({ queryKey: campaignKeys.detail(id) });
      void qc.invalidateQueries({ queryKey: campaignKeys.lists() });
    },
  });
}

/** The Campaign image bot writes the prompt (from the person's own idea when given) and it is saved on the campaign; Groq can take up to a minute. */
export function useWritePrompt() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, version, idea }: { id: string; version: number; idea: string }) =>
      apiSend("POST", `/v1/campaigns/${enc(id)}/prompt`, { version, idea }, promptResultSchema, { timeoutMs: 55_000 }),
    onSuccess: (r) => keep(qc, r.campaign),
  });
}

/** Saves the prompt as the person edited it. */
export function useSavePrompt() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, version, prompt }: { id: string; version: number; prompt: string }) => apiSend("PUT", `/v1/campaigns/${enc(id)}/prompt`, { version, prompt }, campaignSchema),
    onSuccess: (saved) => keep(qc, saved),
  });
}

/** A campaign's dates in words: "10 Dec 2026 to 20 Dec 2026", "From 10 Dec 2026", or "No dates yet". */
export function datesText(c: Pick<Campaign, "starts_on" | "ends_on">): string {
  if (!c.starts_on) return "No dates yet";
  if (!c.ends_on) return `From ${formatDay(c.starts_on)}`;
  if (c.ends_on === c.starts_on) return formatDay(c.starts_on);
  return `${formatDay(c.starts_on)} to ${formatDay(c.ends_on)}`;
}

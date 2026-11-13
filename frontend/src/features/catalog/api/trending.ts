"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend, noContent } from "@/lib/api/client";

/** The trending rail (S6b, S6g): starred products hang on a rail on the store's home page. Everything here is live at once. */

const railPictureSchema = z.object({ asset_id: z.string(), thumb_url: z.string().nullable() });
export type RailPicture = z.infer<typeof railPictureSchema>;

/** The cut-outs a product hangs with on the clothing rail, and what it hangs from. */
export const railPicturesSchema = z.object({
  hang: z.enum(["hanger", "strap"]).catch("strap"),
  front: railPictureSchema.nullable(),
  back: railPictureSchema.nullable(),
  side: railPictureSchema.nullable(),
});
export type RailPictures = z.infer<typeof railPicturesSchema>;
const noPictures: RailPictures = { hang: "strap", front: null, back: null, side: null };

export const RAIL_STYLES = [
  { value: "hanging", label: "Hanging rail", description: "Pieces on leather boards hanging from hooks on a rod, in 3D." },
  { value: "clothing", label: "Clothing rail", description: "Cut-outs on leather hangers and straps along a metal rail." },
] as const;
export const HANGS = [
  { value: "strap", label: "Leather strap", description: "For hats, belts, boots, wallets and other pieces." },
  { value: "hanger", label: "Shoulder hanger", description: "For shirts, jackets and other clothes." },
] as const;

export const trendingItemSchema = z.object({
  product_id: z.string(),
  name: z.string(),
  slug: z.string(),
  status: z.string(),
  image_url: z.string().nullable(),
  on_store: z.boolean(),
  starred_by_name: z.string(),
  starred_at: z.string(),
  pictures: railPicturesSchema.default(noPictures),
});
export type TrendingItem = z.infer<typeof trendingItemSchema>;

export const trendingRailSchema = z.object({
  enabled: z.boolean(),
  eyebrow: z.string(),
  heading: z.string(),
  style: z.enum(["hanging", "clothing"]).catch("hanging"),
  updated_by_name: z.string().default(""),
  updated_at: z.string(),
});
export type TrendingRail = z.infer<typeof trendingRailSchema>;

export const trendingSchema = z.object({ rail: trendingRailSchema, items: z.array(trendingItemSchema), max: z.number().int().positive() });
export type Trending = z.infer<typeof trendingSchema>;

export type RailInput = { enabled: boolean; eyebrow: string; heading: string; style: TrendingRail["style"] };
export type RailPicturesInput = { hang: RailPictures["hang"]; front: string; back: string; side: string };

export const trendingKeys = {
  all: ["catalog", "trending"] as const,
  detail: () => [...trendingKeys.all, "detail"] as const,
};

export function useTrending(enabled = true) {
  return useQuery({ queryKey: trendingKeys.detail(), queryFn: ({ signal }) => apiGet("/v1/trending", trendingSchema, signal), enabled });
}

/** Stars or unstars a product, shown at once and put back if the server says no. */
export function useStar() {
  const qc = useQueryClient();
  const key = trendingKeys.detail();
  return useMutation({
    mutationFn: ({ id, star }: { id: string; name: string; star: boolean }) =>
      apiSend(star ? "PUT" : "DELETE", `/v1/trending/products/${encodeURIComponent(id)}`, undefined, noContent),
    onMutate: async ({ id, name, star }) => {
      await qc.cancelQueries({ queryKey: key });
      const before = qc.getQueryData<Trending>(key);
      if (before) {
        const items = star
          ? before.items.some((i) => i.product_id === id)
            ? before.items
            : [...before.items, { product_id: id, name, slug: "", status: "", image_url: null, on_store: true, starred_by_name: "", starred_at: new Date().toISOString(), pictures: noPictures }]
          : before.items.filter((i) => i.product_id !== id);
        qc.setQueryData<Trending>(key, { ...before, items });
      }
      return { before };
    },
    onError: (_e, _v, ctx) => {
      if (ctx?.before) qc.setQueryData(key, ctx.before);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: trendingKeys.all }),
  });
}

export function useReorderTrending() {
  const qc = useQueryClient();
  const key = trendingKeys.detail();
  return useMutation({
    mutationFn: (ids: string[]) => apiSend("PUT", "/v1/trending/order", { ids }, noContent),
    onMutate: async (ids) => {
      await qc.cancelQueries({ queryKey: key });
      const before = qc.getQueryData<Trending>(key);
      if (before) {
        const byId = new Map(before.items.map((i) => [i.product_id, i]));
        qc.setQueryData<Trending>(key, { ...before, items: ids.map((id) => byId.get(id)).filter((i): i is TrendingItem => i !== undefined) });
      }
      return { before };
    },
    onError: (_e, _ids, ctx) => {
      if (ctx?.before) qc.setQueryData(key, ctx.before);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: trendingKeys.all }),
  });
}

export function useSaveRail() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: RailInput) => apiSend("PUT", "/v1/trending/rail", body, trendingRailSchema),
    onSuccess: (rail) => {
      const before = qc.getQueryData<Trending>(trendingKeys.detail());
      if (before) qc.setQueryData<Trending>(trendingKeys.detail(), { ...before, rail });
    },
    onSettled: () => qc.invalidateQueries({ queryKey: trendingKeys.all }),
  });
}

/** Saves a starred product's clothing rail cut-outs. Live at once. */
export function useSaveRailPictures(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: RailPicturesInput) => apiSend("PUT", `/v1/trending/products/${encodeURIComponent(productId)}/pictures`, body, railPicturesSchema),
    onSuccess: (pictures) => {
      const before = qc.getQueryData<Trending>(trendingKeys.detail());
      if (before) qc.setQueryData<Trending>(trendingKeys.detail(), { ...before, items: before.items.map((i) => (i.product_id === productId ? { ...i, pictures } : i)) });
    },
    onSettled: () => qc.invalidateQueries({ queryKey: trendingKeys.all }),
  });
}

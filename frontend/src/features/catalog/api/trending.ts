"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend, noContent } from "@/lib/api/client";

/** The trending rail (S6b, S6g): starred products hang on a rail on the store's home page. Everything here is live at once. */

const railPictureSchema = z.object({ asset_id: z.string(), thumb_url: z.string().nullable() });
export type RailPicture = z.infer<typeof railPictureSchema>;

/** The cut-outs a product hangs with on the clothing rail, and what it hangs from. */
export const railPicturesSchema = z.object({
  hang: z.enum(["hanger", "strap", "photo"]).catch("strap"),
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
  { value: "photo", label: "Hanger in the photo", description: "The cut-outs already show their own hanger and hook at the top." },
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
});
export type TrendingItem = z.infer<typeof trendingItemSchema>;

/** One product on the clothing rail (S6g): its own list, with its cut-outs and what it hangs from. */
/** A piece's real 3D model. When set, the store shows it instead of the cut-outs. */
export const railModelSchema = z.object({ name: z.string(), credit: z.string().default(""), url: z.string() });
export type RailModel = z.infer<typeof railModelSchema>;

export const clothingItemSchema = z.object({
  product_id: z.string(),
  name: z.string(),
  slug: z.string(),
  status: z.string(),
  image_url: z.string().nullable(),
  on_store: z.boolean(),
  added_by_name: z.string(),
  added_at: z.string(),
  pictures: railPicturesSchema.default(noPictures),
  model: railModelSchema.nullable().default(null),
  /** What the store shows for this piece: its pictures or its 3D model, never both. */
  show: z.enum(["pictures", "model"]).catch("pictures"),
});
export type ClothingItem = z.infer<typeof clothingItemSchema>;

export const trendingRailSchema = z.object({
  enabled: z.boolean(),
  eyebrow: z.string(),
  heading: z.string(),
  style: z.enum(["hanging", "clothing"]).catch("hanging"),
  updated_by_name: z.string().default(""),
  updated_at: z.string(),
});
export type TrendingRail = z.infer<typeof trendingRailSchema>;

export const trendingSchema = z.object({
  rail: trendingRailSchema,
  items: z.array(trendingItemSchema),
  clothing: z.array(clothingItemSchema).default([]),
  max: z.number().int().positive(),
});
export type Trending = z.infer<typeof trendingSchema>;

export type RailInput = { enabled: boolean; eyebrow: string; heading: string };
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
            : [...before.items, { product_id: id, name, slug: "", status: "", image_url: null, on_store: true, starred_by_name: "", starred_at: new Date().toISOString() }]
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

/** Saves the cut-outs of a piece on the clothing rail and what it hangs from. Live at once. */
export function useSaveRailPictures(productId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: RailPicturesInput) => apiSend("PUT", `/v1/clothing-rail/products/${encodeURIComponent(productId)}/pictures`, body, railPicturesSchema),
    onSuccess: (pictures) => {
      const before = qc.getQueryData<Trending>(trendingKeys.detail());
      if (before) qc.setQueryData<Trending>(trendingKeys.detail(), { ...before, clothing: before.clothing.map((i) => (i.product_id === productId ? { ...i, pictures } : i)) });
    },
    onSettled: () => qc.invalidateQueries({ queryKey: trendingKeys.all }),
  });
}

/** The toggle: which rail the home page shows. Shown at once and put back if the server says no. */
export function useRailStyle() {
  const qc = useQueryClient();
  const key = trendingKeys.detail();
  return useMutation({
    mutationFn: (style: TrendingRail["style"]) => apiSend("PUT", "/v1/trending/style", { style }, trendingRailSchema),
    onMutate: async (style) => {
      await qc.cancelQueries({ queryKey: key });
      const before = qc.getQueryData<Trending>(key);
      if (before) qc.setQueryData<Trending>(key, { ...before, rail: { ...before.rail, style } });
      return { before };
    },
    onError: (_e, _v, ctx) => {
      if (ctx?.before) qc.setQueryData(key, ctx.before);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: trendingKeys.all }),
  });
}

/** Hangs products on the clothing rail, in the order picked. */
/** Stars several products at once, at the end of the hanging rail in the order picked. All or none, like the clothing rail. */
export function useStarMany() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (ids: string[]) => apiSend("PUT", "/v1/trending/products", { ids }, noContent),
    onSettled: () => qc.invalidateQueries({ queryKey: trendingKeys.all }),
  });
}

export function useAddToClothingRail() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (ids: string[]) => apiSend("PUT", "/v1/clothing-rail/products", { ids }, noContent),
    onSettled: () => qc.invalidateQueries({ queryKey: trendingKeys.all }),
  });
}

/** Takes a product off the clothing rail, shown at once. */
export function useRemoveFromClothingRail() {
  const qc = useQueryClient();
  const key = trendingKeys.detail();
  return useMutation({
    mutationFn: ({ id }: { id: string; name: string }) => apiSend("DELETE", `/v1/clothing-rail/products/${encodeURIComponent(id)}`, undefined, noContent),
    onMutate: async ({ id }) => {
      await qc.cancelQueries({ queryKey: key });
      const before = qc.getQueryData<Trending>(key);
      if (before) qc.setQueryData<Trending>(key, { ...before, clothing: before.clothing.filter((i) => i.product_id !== id) });
      return { before };
    },
    onError: (_e, _v, ctx) => {
      if (ctx?.before) qc.setQueryData(key, ctx.before);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: trendingKeys.all }),
  });
}

export function useReorderClothingRail() {
  const qc = useQueryClient();
  const key = trendingKeys.detail();
  return useMutation({
    mutationFn: (ids: string[]) => apiSend("PUT", "/v1/clothing-rail/order", { ids }, noContent),
    onMutate: async (ids) => {
      await qc.cancelQueries({ queryKey: key });
      const before = qc.getQueryData<Trending>(key);
      if (before) {
        const byId = new Map(before.clothing.map((i) => [i.product_id, i]));
        qc.setQueryData<Trending>(key, { ...before, clothing: ids.map((id) => byId.get(id)).filter((i): i is ClothingItem => i !== undefined) });
      }
      return { before };
    },
    onError: (_e, _ids, ctx) => {
      if (ctx?.before) qc.setQueryData(key, ctx.before);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: trendingKeys.all }),
  });
}

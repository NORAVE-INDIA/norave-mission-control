"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { PROCESSING_TIMEOUT_MS } from "@/features/media/api/hooks";
import { mediaKeys } from "@/features/media/api/keys";
import { mediaAssetSchema } from "@/features/media/api/schemas";
import { apiGet, apiSend, noContent } from "@/lib/api/client";

/**
 * Looks (S6h): one photo tagged with up to 8 products by pins, on the men's side, the women's or both. A cut-out walks
 * the runway; a scene is a whole photo with a line of words and up to 4 closer photos, for the women's Lookbook. Every
 * change is live at once, like stock.
 */

export const MAX_LOOKS = 24;
export const MAX_PINS = 8;
export const MAX_TITLE = 80;
export const MAX_LINE = 160;
export const MAX_SHOTS = 4;

export const lookPinSchema = z.object({
  product_id: z.string(),
  name: z.string(),
  slug: z.string(),
  status: z.string(),
  /** Across the photo, 0 left to 1 right. */
  x: z.number(),
  /** Down the photo, 0 top to 1 bottom. */
  y: z.number(),
  price_paise: z.number().nullable(),
  mrp_paise: z.number().nullable(),
  image_url: z.string().nullable(),
  on_store: z.boolean(),
});
export type LookPin = z.infer<typeof lookPinSchema>;

/** One closer photo of a scene, and the piece it is about. */
export const lookShotSchema = z.object({
  asset_id: z.string(),
  product_id: z.string().nullable(),
  product_name: z.string().default(""),
  image_url: z.string().nullable(),
  alt_text: z.string().default(""),
  focus_x: z.number(),
  focus_y: z.number(),
});
export type LookShot = z.infer<typeof lookShotSchema>;

export const lookSchema = z.object({
  id: z.string(),
  title: z.string(),
  /** A short line under the title, on the women's side. */
  line: z.string().default(""),
  side: z.enum(["men", "women", "both"]).catch("men"),
  kind: z.enum(["cut_out", "scene"]).catch("cut_out"),
  focus_x: z.number().default(50),
  focus_y: z.number().default(50),
  position: z.number(),
  visible: z.boolean(),
  asset_id: z.string(),
  alt_text: z.string(),
  image_url: z.string().nullable(),
  thumb_url: z.string().nullable(),
  piece_count: z.number(),
  /** Shown on the store right now. */
  on_store: z.boolean(),
  can_show: z.boolean(),
  /** Plain words for why it cannot be shown, or why the store hides it. */
  reason: z.string(),
  pins: z.array(lookPinSchema).default([]),
  shots: z.array(lookShotSchema).default([]),
  updated_at: z.string(),
});
export type Look = z.infer<typeof lookSchema>;

export const lookListSchema = z.object({ looks: z.array(lookSchema), max: z.number().default(MAX_LOOKS), max_pins: z.number().default(MAX_PINS) });
export type LookList = z.infer<typeof lookListSchema>;

export const productLookSchema = z.object({ id: z.string(), title: z.string(), visible: z.boolean(), alt_text: z.string(), thumb_url: z.string().nullable() });
export type ProductLook = z.infer<typeof productLookSchema>;
const productLooksSchema = z.object({ looks: z.array(productLookSchema) });

export type PinInput = { product_id: string; x: number; y: number };

export const lookKeys = {
  all: ["catalog", "looks"] as const,
  list: () => [...lookKeys.all, "list"] as const,
  details: () => [...lookKeys.all, "detail"] as const,
  detail: (id: string) => [...lookKeys.details(), id] as const,
  ofProduct: (productId: string) => [...lookKeys.all, "product", productId] as const,
  /** Kept outside `all`, so saving a look never reloads the frame of the dialog that is closing. */
  fit: (assetId: string) => ["catalog", "look-fit", assetId] as const,
};

const placeSchema = z.object({ height: z.number(), x: z.number(), y: z.number() });

/** How a cut-out can be placed on the look frame: the photo, the box round the model, and the limits. */
export const lookFitSchema = z.object({
  image_url: z.string(),
  width: z.number(),
  height: z.number(),
  subject: z.tuple([z.number(), z.number(), z.number(), z.number()]),
  min_height: z.number(),
  max_height: z.number(),
  edge_gap: z.number(),
  side_gap: z.number(),
  centre_drift: z.number(),
  /** The house place, where every fitted look stands unless moved. */
  place: placeSchema,
});
export type LookFit = z.infer<typeof lookFitSchema>;

/** The look frame for a photo. A refusal (a solid background, a photo too small) comes back as the error, in plain words. */
export function useLookFit(assetId: string | null) {
  return useQuery({
    queryKey: lookKeys.fit(assetId ?? ""),
    enabled: assetId !== null,
    retry: false,
    queryFn: ({ signal }) => apiGet(`/v1/media/${enc(assetId ?? "")}/look-fit`, lookFitSchema, signal, { timeoutMs: PROCESSING_TIMEOUT_MS }),
  });
}

/**
 * Fits the photo to the look frame at the chosen place (a new photo in the media library, the original kept), then
 * adds the look from it. Fitting the same photo to the same place twice reuses the photo made the first time.
 */
export function useFitAndCreateLook() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ assetId, place }: { assetId: string; place: { height: number; x: number; y: number } }) => {
      const fitted = await apiSend("POST", `/v1/media/${enc(assetId)}/look-fit`, { place }, mediaAssetSchema, { timeoutMs: PROCESSING_TIMEOUT_MS });
      return apiSend("POST", "/v1/looks", { asset_id: fitted.id }, lookSchema);
    },
    onSettled: () => Promise.all([qc.invalidateQueries({ queryKey: lookKeys.all }), qc.invalidateQueries({ queryKey: mediaKeys.all })]),
  });
}

const enc = encodeURIComponent;

export function useLooks() {
  return useQuery({ queryKey: lookKeys.list(), queryFn: ({ signal }) => apiGet("/v1/looks", lookListSchema, signal) });
}

export function useLook(id: string) {
  return useQuery({ queryKey: lookKeys.detail(id), queryFn: ({ signal }) => apiGet(`/v1/looks/${enc(id)}`, lookSchema, signal) });
}

/** The looks a product is tagged in, for the product editor. */
export function useProductLooks(productId: string) {
  return useQuery({ queryKey: lookKeys.ofProduct(productId), queryFn: ({ signal }) => apiGet(`/v1/products/${enc(productId)}/looks`, productLooksSchema, signal) });
}

/** Adds a look from a photo already in the media library. It starts hidden. Left out, the side is Men and the kind a cut-out. */
export function useCreateLook() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { asset_id: string; title?: string; side?: Look["side"]; kind?: Look["kind"] }) => apiSend("POST", "/v1/looks", body, lookSchema),
    onSettled: () => qc.invalidateQueries({ queryKey: lookKeys.all }),
  });
}

/** Saves a look's answer into the cache so the editor and the list agree at once. */
function useKeep() {
  const qc = useQueryClient();
  return (look: Look) => {
    qc.setQueryData<Look>(lookKeys.detail(look.id), look);
    qc.setQueryData<LookList>(lookKeys.list(), (before) => (before ? { ...before, looks: before.looks.map((l) => (l.id === look.id ? { ...look, pins: [], shots: [] } : l)) } : before));
  };
}

export type LookPatch = { title?: string; line?: string; side?: Look["side"]; focus_x?: number; focus_y?: number; visible?: boolean };

export function useUpdateLook(id: string) {
  const qc = useQueryClient();
  const keep = useKeep();
  return useMutation({
    mutationFn: (body: LookPatch) => apiSend("PATCH", `/v1/looks/${enc(id)}`, body, lookSchema),
    onSuccess: keep,
    onSettled: () => qc.invalidateQueries({ queryKey: lookKeys.all }),
  });
}

export function useSetPins(id: string) {
  const qc = useQueryClient();
  const keep = useKeep();
  return useMutation({
    mutationFn: (pins: PinInput[]) => apiSend("PUT", `/v1/looks/${enc(id)}/pins`, { pins }, lookSchema),
    onSuccess: keep,
    onSettled: () => qc.invalidateQueries({ queryKey: lookKeys.all }),
  });
}

/** Saves the closer photos of a scene, all of them in order. */
export function useSetShots(id: string) {
  const qc = useQueryClient();
  const keep = useKeep();
  return useMutation({
    mutationFn: (shots: readonly LookShot[]) =>
      apiSend("PUT", `/v1/looks/${enc(id)}/shots`, { shots: shots.map((s) => ({ asset_id: s.asset_id, product_id: s.product_id, focus_x: s.focus_x, focus_y: s.focus_y })) }, lookSchema),
    onSuccess: keep,
    onSettled: () => qc.invalidateQueries({ queryKey: lookKeys.all }),
  });
}

/** Reorders the looks, shown at once and put back if the server says no. */
export function useReorderLooks() {
  const qc = useQueryClient();
  const key = lookKeys.list();
  return useMutation({
    mutationFn: (ids: string[]) => apiSend("PUT", "/v1/looks/order", { ids }, noContent),
    onMutate: async (ids) => {
      await qc.cancelQueries({ queryKey: key });
      const before = qc.getQueryData<LookList>(key);
      if (before) {
        const byId = new Map(before.looks.map((l) => [l.id, l]));
        qc.setQueryData<LookList>(key, { ...before, looks: ids.map((i) => byId.get(i)).filter((l): l is Look => l !== undefined) });
      }
      return { before };
    },
    onError: (_e, _ids, ctx) => {
      if (ctx?.before) qc.setQueryData(key, ctx.before);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: lookKeys.all }),
  });
}

export function useDeleteLook() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiSend("DELETE", `/v1/looks/${enc(id)}`, undefined, noContent),
    onSettled: () => qc.invalidateQueries({ queryKey: lookKeys.all }),
  });
}

/** Tags a product in a look at the middle of the photo, so the person can then drag the pin where it belongs. */
export function useTagProduct() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ lookId, productId }: { lookId: string; productId: string }) => {
      const look = await apiGet(`/v1/looks/${enc(lookId)}`, lookSchema);
      const pins: PinInput[] = [...look.pins.map((p) => ({ product_id: p.product_id, x: p.x, y: p.y })), { product_id: productId, x: 0.5, y: 0.5 }];
      return apiSend("PUT", `/v1/looks/${enc(lookId)}/pins`, { pins }, lookSchema);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: lookKeys.all }),
  });
}

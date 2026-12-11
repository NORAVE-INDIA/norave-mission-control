import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { apiDownload, apiGet, apiSend } from "@/lib/api/client";

/** The visiting card's lines (Phase 17d2); the brand itself comes from Brand and site and is never typed. */
export const cardSchema = z.object({
  name: z.string(),
  title: z.string(),
  subtext: z.string(),
  tagline: z.string(),
  phone: z.string(),
  email: z.string(),
  shop: z.string(),
  instagram: z.string(),
});
export type CardLines = z.infer<typeof cardSchema>;
export type CardFormat = "pdf" | "front" | "back";
export const cardTemplateSchema = cardSchema.omit({ name: true });
export const cardStateSchema = z.object({ brand: z.string(), card: cardSchema, defaults: cardSchema, version: z.number().int().nonnegative() });
export type CardState = z.infer<typeof cardStateSchema>;
export const cardKey = ["tools", "card"] as const;

export function readCard(signal?: AbortSignal) {
  return apiGet("/v1/tools/card", cardStateSchema, signal);
}

/** Save only the team fields, over the version read. A name is never part of the shared template. */
export function saveCardDefaults(card: CardLines, version: number) {
  return apiSend("PUT", "/v1/tools/card/defaults", { defaults: cardTemplateSchema.parse(card), version }, cardStateSchema);
}

/** Where the form starts: the person's name, the brand's contact and Instagram, the store's address. */
export function useCardStart() {
  return useQuery({
    queryKey: cardKey,
    queryFn: ({ signal }) => readCard(signal),
    staleTime: 5 * 60_000,
  });
}

/** Makes the card: the print PDF, or a picture of the front or the back. */
export function makeCard(lines: CardLines, format: CardFormat) {
  return apiDownload(`/v1/tools/card?format=${format}`, lines);
}

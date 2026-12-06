import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { apiDownload, apiGet } from "@/lib/api/client";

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

/** Where the form starts: the person's name, the brand's contact and Instagram, the store's address. */
export function useCardStart() {
  return useQuery({
    queryKey: ["tools", "card"],
    queryFn: ({ signal }) => apiGet("/v1/tools/card", z.object({ brand: z.string(), card: cardSchema }), signal),
    staleTime: 5 * 60_000,
  });
}

/** Makes the card: the print PDF, or a picture of the front or the back. */
export function makeCard(lines: CardLines, format: CardFormat) {
  return apiDownload(`/v1/tools/card?format=${format}`, lines);
}

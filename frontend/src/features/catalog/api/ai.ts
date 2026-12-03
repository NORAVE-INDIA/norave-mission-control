import { useMutation, useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend } from "@/lib/api/client";

/** What the AI button can do with a product's search text (Phase 2). Write starts from the product's own facts. */
export type SeoAction = "write" | "rephrase" | "shorter" | "luxury";

export const seoDraftSchema = z.object({
  title: z.string(),
  description: z.string(),
  /** House rules the answer still breaks after one retry; the person decides. */
  problems: z.array(z.string()).default([]),
});
export type SeoDraft = z.infer<typeof seoDraftSchema>;

/** Whether a Groq key is saved. Without one the button stays hidden; asked only by people who edit products. */
export function useAiReady(enabled: boolean) {
  return useQuery({
    queryKey: ["ai", "ready"],
    queryFn: ({ signal }) => apiGet("/v1/ai", z.object({ ready: z.boolean() }), signal),
    enabled,
    staleTime: 5 * 60 * 1000,
  });
}

export function useSeoDraft(productId: string) {
  return useMutation({
    mutationFn: (action: SeoAction) => apiSend("POST", `/v1/products/${encodeURIComponent(productId)}/seo-draft`, { action }, seoDraftSchema),
  });
}

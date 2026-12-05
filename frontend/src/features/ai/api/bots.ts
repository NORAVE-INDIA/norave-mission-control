import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend } from "@/lib/api/client";

export const botSchema = z.object({
  key: z.string(),
  name: z.string(),
  description: z.string(),
  prompt: z.string(),
  /** The built-in words, which Restore default puts back into the box (Phase D). */
  builtin: z.string().default(""),
  enabled: z.boolean(),
  /** The words differ from the built-in ones. */
  edited: z.boolean(),
  updated_at: z.string(),
  updated_by: z.string(),
  can_edit: z.boolean(),
});
export type Bot = z.infer<typeof botSchema>;

const keys = { all: ["ai-bots"] as const };

export function useBots() {
  return useQuery({ queryKey: keys.all, queryFn: ({ signal }) => apiGet("/v1/ai/bots", z.object({ items: z.array(botSchema) }), signal) });
}

/** Saves a bot's words or switch, or puts its built-in words back (reset). */
export function useSaveBot() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ key, ...body }: { key: string; prompt?: string; enabled?: boolean; reset?: boolean }) =>
      apiSend("PATCH", `/v1/ai/bots/${encodeURIComponent(key)}`, body, botSchema),
    onSuccess: () => void qc.invalidateQueries({ queryKey: keys.all }),
  });
}

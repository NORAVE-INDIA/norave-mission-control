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
  /** The variables its words may hold, as {name} (Phase D, Df). */
  vars: z.array(z.object({ name: z.string(), meaning: z.string(), usual: z.string() })).default([]),
  enabled: z.boolean(),
  /** The words differ from the built-in ones. */
  edited: z.boolean(),
  updated_at: z.string(),
  updated_by: z.string(),
  can_edit: z.boolean(),
});
export type Bot = z.infer<typeof botSchema>;

const keys = { all: ["ai-bots"] as const };

/** A field with word help, for trying the word bots on. */
export const aiFieldSchema = z.object({ key: z.string(), what: z.string(), max: z.number() });
export type AiField = z.infer<typeof aiFieldSchema>;

export function useBots() {
  return useQuery({
    queryKey: keys.all,
    queryFn: ({ signal }) => apiGet("/v1/ai/bots", z.object({ items: z.array(botSchema), fields: z.array(aiFieldSchema).default([]) }), signal),
  });
}

export const testResultSchema = z.object({
  title: z.string().default(""),
  description: z.string().default(""),
  text: z.string().default(""),
  problems: z.array(z.string()).default([]),
});
export type TestResult = z.infer<typeof testResultSchema>;

export type BotTest = { prompt: string; vars: Record<string, string>; product_id?: string; collection_id?: string; field?: string; text?: string };

/** Runs a bot with the words in the box, saved or not, on a real sample. Nothing is saved. */
export function useTestBot(key: string) {
  return useMutation({
    mutationFn: (body: BotTest) => apiSend("POST", `/v1/ai/bots/${encodeURIComponent(key)}/test`, body, testResultSchema, { timeoutMs: 55_000 }),
  });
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

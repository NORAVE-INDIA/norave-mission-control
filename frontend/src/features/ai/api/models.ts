import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend } from "@/lib/api/client";

/** One AI job's model (Phase D, Da). `offered` is null when Groq's list was not read (it is read only for people who may change it). */
export const modelChoiceSchema = z.object({
  purpose: z.string(),
  label: z.string(),
  what: z.string(),
  model: z.string(),
  default: z.string(),
  offered: z.boolean().nullable(),
  default_offered: z.boolean().nullable(),
  updated_by: z.string(),
  updated_at: z.string(),
});
export type ModelChoice = z.infer<typeof modelChoiceSchema>;

/** A model Groq offers now: its maker, how many tokens it reads at once and when Groq added it. */
export const groqModelSchema = z.object({ id: z.string(), maker: z.string(), context: z.number(), added: z.string() });
export type GroqModel = z.infer<typeof groqModelSchema>;

export const modelsViewSchema = z.object({
  items: z.array(modelChoiceSchema),
  choices: z.array(groqModelSchema),
  /** Why Groq's list is missing, in plain words, and as a code: no_key and key_refused are fixed in Integrations. */
  problem: z.string(),
  problem_code: z.string().default(""),
  can_edit: z.boolean(),
});
export type ModelsView = z.infer<typeof modelsViewSchema>;

const keys = { all: ["ai-models"] as const };
/** Every model save carries this key, so the card waits while any one is being tried. */
export const chooseModelKey = ["ai-models", "choose"] as const;

/** The card reads Groq's live list for owners and admins, so it is not read again on every return to the tab. */
export function useModels() {
  return useQuery({ queryKey: keys.all, queryFn: ({ signal }) => apiGet("/v1/ai/models", modelsViewSchema, signal), refetchOnWindowFocus: false });
}

/** Tries a model and saves it for the job, or puts the job back to its default model (reset). Answers the whole card. */
export function useChooseModel() {
  const qc = useQueryClient();
  return useMutation({
    mutationKey: chooseModelKey,
    mutationFn: ({ purpose, ...body }: { purpose: string; model?: string; reset?: boolean }) =>
      apiSend("PUT", `/v1/ai/models/${encodeURIComponent(purpose)}`, body, modelsViewSchema, { timeoutMs: 55_000 }),
    onSuccess: (view) => qc.setQueryData(keys.all, view),
  });
}

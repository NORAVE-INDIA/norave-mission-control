import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend } from "@/lib/api/client";

import { campaignKeys } from "./campaigns";
import { type EmailInput } from "./emails";

/**
 * Journeys (15f): emails that go on their own when a batch opens, a size is back, a checkout is left unpaid or a buyer has been away.
 * Everyone who sees campaigns reads them; owners, admins and editors change their words and wait; owners and admins
 * switch them on or off.
 */
export const NO_CHANGE = "Only owners, admins and editors change journeys.";
export const NO_SWITCH = "Only owners and admins switch journeys on or off.";

const inputSchema = z.object({ subject: z.string(), body: z.string(), button_label: z.string(), button_path: z.string() });

const journeySchema = z.object({
  kind: z.string(),
  title: z.string(),
  when: z.string(),
  who: z.string(),
  on: z.boolean(),
  on_since: z.string().nullable(),
  wait_hours: z.number(),
  min_wait: z.number(),
  max_wait: z.number(),
  wait_days: z.boolean(),
  batch: z.boolean(),
  review: z.boolean().catch(false),
  piece: z.boolean().catch(false),
  words: inputSchema,
  defaults: inputSchema,
  sent: z.number(),
  waiting: z.number(),
  unsubscribed: z.number(),
  updated_by: z.string(),
  updated_at: z.string(),
});
export type Journey = z.infer<typeof journeySchema>;

export const journeysSchema = z.object({
  items: z.array(journeySchema),
  daily_share: z.number(),
  team_only: z.boolean(),
  can_edit: z.boolean(),
  can_switch: z.boolean(),
});
export type Journeys = z.infer<typeof journeysSchema>;

const previewSchema = z.object({ subject: z.string(), html: z.string(), text: z.string() });
const testSchema = z.object({ sent_to: z.string() });

export const journeyKeys = { all: [...campaignKeys.all, "journeys"] as const };

const base = (kind: string) => `/v1/campaigns/journeys/${encodeURIComponent(kind)}`;

export function useJourneys() {
  return useQuery({ queryKey: journeyKeys.all, queryFn: ({ signal }) => apiGet("/v1/campaigns/journeys", journeysSchema, signal) });
}

/** The email as shoppers get it, with a sample name, product and batch. */
export function previewJourney(kind: string) {
  return (draft: EmailInput, signal: AbortSignal) => apiSend("POST", `${base(kind)}/preview`, draft, previewSchema, { signal, timeoutMs: 15_000 });
}

/** Every change answers every journey; it replaces ours. */
function useJourneysChange<V>(call: (v: V) => Promise<Journeys>) {
  const qc = useQueryClient();
  return useMutation({ mutationFn: call, onSuccess: (data) => qc.setQueryData(journeyKeys.all, data) });
}

/** A journey's words and wait, saved together. */
export function useSaveJourney() {
  // updated_at is when the screen read the journey: the server turns down a save over a newer change.
  return useJourneysChange(({ kind, ...body }: EmailInput & { kind: string; wait_hours: number; updated_at: string }) => apiSend("PUT", base(kind), body, journeysSchema));
}

export function useSwitchJourney() {
  return useJourneysChange(({ kind, on }: { kind: string; on: boolean }) => apiSend("POST", `${base(kind)}/switch`, { on }, journeysSchema));
}

export function useTestJourney(kind: string) {
  return useMutation({ mutationFn: (draft: EmailInput) => apiSend("POST", `${base(kind)}/test`, draft, testSchema, { timeoutMs: 35_000 }) });
}

/** How long a journey waits, in words: "At once", "3 hours after", "90 days after". */
export function waitText(j: Pick<Journey, "wait_hours" | "wait_days" | "max_wait">): string {
  if (j.max_wait === 0) return "At once";
  if (j.wait_days) {
    const d = Math.round(j.wait_hours / 24);
    return `${d} ${d === 1 ? "day" : "days"} after`;
  }
  return `${j.wait_hours} ${j.wait_hours === 1 ? "hour" : "hours"} after`;
}

/** The waits a journey offers, within its bounds, always with the one it has now. */
export function waitChoices(j: Pick<Journey, "min_wait" | "max_wait" | "wait_days" | "wait_hours">): number[] {
  const steps = j.wait_days ? [3, 5, 7, 10, 14, 21, 30, 45, 60, 90, 120, 180, 270, 365].map((d) => d * 24) : [1, 2, 3, 6, 12, 24, 48, 72];
  const inRange = steps.filter((h) => h >= j.min_wait && h <= j.max_wait);
  return inRange.includes(j.wait_hours) ? inRange : [...inRange, j.wait_hours].sort((a, b) => a - b);
}

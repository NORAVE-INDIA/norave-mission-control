import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend } from "@/lib/api/client";

import { campaignKeys, campaignStates } from "./campaigns";
import { emailStates } from "./emails";

/**
 * The campaign calendar (15e): a month of campaign days and their emails, and each member's own private calendar link
 * that Google Calendar reads. Everyone who sees campaigns has both; the link is answered only once, when it is made.
 */
const calendarCampaignSchema = z.object({
  id: z.string(),
  title: z.string(),
  code: z.string(),
  state: z.enum(campaignStates),
  starts_on: z.string(),
  ends_on: z.string().nullable(),
});
export type CalendarCampaign = z.infer<typeof calendarCampaignSchema>;

const calendarEmailSchema = z.object({
  id: z.string(),
  campaign_id: z.string(),
  campaign_title: z.string(),
  subject: z.string(),
  state: z.enum(emailStates),
  at: z.string(),
});
export type CalendarEmail = z.infer<typeof calendarEmailSchema>;

const monthSchema = z.object({ month: z.string(), campaigns: z.array(calendarCampaignSchema), emails: z.array(calendarEmailSchema) });
export type CalendarMonth = z.infer<typeof monthSchema>;

const linkSchema = z.object({ on: z.boolean(), made_at: z.string().nullable(), read_at: z.string().nullable(), url: z.string().optional() });
export type CalendarLink = z.infer<typeof linkSchema>;

const okSchema = z.object({ ok: z.boolean() });

const calendarKeys = {
  all: [...campaignKeys.all, "calendar"] as const,
  month: (m: string) => [...calendarKeys.all, "month", m] as const,
  link: () => [...calendarKeys.all, "link"] as const,
};

export function useCalendarMonth(month: string) {
  return useQuery({
    queryKey: calendarKeys.month(month),
    queryFn: ({ signal }) => apiGet(`/v1/campaigns/calendar?month=${encodeURIComponent(month)}`, monthSchema, signal),
    placeholderData: (previous) => previous,
    staleTime: 30_000,
  });
}

export function useCalendarLink() {
  return useQuery({ queryKey: calendarKeys.link(), queryFn: ({ signal }) => apiGet("/v1/campaigns/calendar/link", linkSchema, signal) });
}

/** Makes the member a new link; the old one stops at once. The answer is the only time the link is shown. */
export function useMakeCalendarLink() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiSend("POST", "/v1/campaigns/calendar/link", undefined, linkSchema),
    onSuccess: (made) => qc.setQueryData(calendarKeys.link(), { on: made.on, made_at: made.made_at, read_at: made.read_at }),
  });
}

export function useRemoveCalendarLink() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiSend("DELETE", "/v1/campaigns/calendar/link", undefined, okSchema),
    onSuccess: () => qc.setQueryData(calendarKeys.link(), { on: false, made_at: null, read_at: null }),
  });
}

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { type DownloadFormat } from "@/components/shared/download-menu";
import { apiDownload, apiGet, apiSend, saveDownload } from "@/lib/api/client";

import { campaignKeys } from "./campaigns";

/**
 * A campaign's emails (15d): written here, sent by the store to the campaign's people who said yes to offers, under the
 * store's rules (the yes checked again at sending, one email a person a day, never at night, a daily share). Everyone who
 * sees campaigns reads them; owners, admins and editors write and test; owners and admins send, call back and stop.
 */
export const NO_WRITE = "Only owners, admins and editors write campaign emails.";
export const NO_SEND = "Only owners and admins send emails to shoppers.";
export const NO_LOG = "Only owners and admins see who got it.";

/** The limits the store keeps (MaxSubject and the others in the campaigns package). */
export const EMAIL_LIMITS = { subject: 150, body: 5000, buttonLabel: 40, buttonPath: 300, emails: 20 } as const;

export const emailStates = ["draft", "scheduled", "sent", "stopped"] as const;
export type EmailState = (typeof emailStates)[number];

const emailSchema = z.object({
  id: z.string(),
  subject: z.string(),
  body: z.string(),
  button_label: z.string(),
  button_path: z.string(),
  state: z.enum(emailStates),
  send_at: z.string().nullable(),
  handed_at: z.string().nullable(),
  stopped_at: z.string().nullable(),
  people: z.number(),
  sent: z.number(),
  waiting: z.number(),
  said_no: z.number(),
  called_off: z.number(),
  cannot: z.number(),
  failed: z.number(),
  unsubscribed: z.number(),
  updated_at: z.string(),
  updated_by: z.string(),
  sent_by: z.string(),
});
export type CampaignEmail = z.infer<typeof emailSchema>;

const inputSchema = z.object({ subject: z.string(), body: z.string(), button_label: z.string(), button_path: z.string() });
export type EmailInput = z.infer<typeof inputSchema>;

export const emailsSchema = z.object({
  emails: z.array(emailSchema),
  defaults: inputSchema,
  reach: z.number(),
  left_out: z.number(),
  results: z.object({ visits: z.number(), paid_orders: z.number() }),
  daily_share: z.number(),
  team_only: z.boolean(),
  can_edit: z.boolean(),
  can_send: z.boolean(),
  can_see_log: z.boolean(),
});
export type CampaignEmails = z.infer<typeof emailsSchema>;

const previewSchema = z.object({ subject: z.string(), html: z.string(), text: z.string() });
const testSchema = z.object({ sent_to: z.string() });

const logEntrySchema = z.object({
  id: z.string(),
  customer_id: z.string(),
  name: z.string(),
  email: z.string(),
  status: z.string(),
  reason: z.string(),
  at: z.string().nullable(),
  unsub_at: z.string().nullable(),
});
export type LogEntry = z.infer<typeof logEntrySchema>;
const logSchema = z.object({ items: z.array(logEntrySchema), total: z.number(), page: z.number(), page_size: z.number() });

/** Under the campaign's own key, so deleting the campaign drops them too. */
export const emailKeys = {
  all: (id: string) => [...campaignKeys.detail(id), "emails"] as const,
  log: (id: string, emailId: string, page: number) => [...emailKeys.all(id), "log", emailId, page] as const,
};

const enc = encodeURIComponent;
const base = (id: string) => `/v1/campaigns/${enc(id)}/emails`;

export function useCampaignEmails(id: string) {
  return useQuery({ queryKey: emailKeys.all(id), queryFn: ({ signal }) => apiGet(base(id), emailsSchema, signal) });
}

/** The email as shoppers get it, {first_name} filled with a sample name. Nothing is saved or sent. */
export function previewCampaignEmail(id: string) {
  return (draft: EmailInput, signal: AbortSignal) => apiSend("POST", `${base(id)}/preview`, draft, previewSchema, { signal, timeoutMs: 15_000 });
}

/** Every change answers the whole list; it replaces ours, and the campaign list reads its state again. */
function useEmailsChange<V>(id: string, call: (v: V) => Promise<CampaignEmails>) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: call,
    onSuccess: (data) => {
      qc.setQueryData(emailKeys.all(id), data);
      void qc.invalidateQueries({ queryKey: campaignKeys.lists() });
    },
  });
}

export function useSaveEmail(id: string) {
  return useEmailsChange(id, ({ emailId, ...body }: EmailInput & { emailId?: string }) =>
    emailId ? apiSend("PUT", `${base(id)}/${enc(emailId)}`, body, emailsSchema) : apiSend("POST", base(id), body, emailsSchema),
  );
}

export function useDeleteEmail(id: string) {
  return useEmailsChange(id, (emailId: string) => apiSend("DELETE", `${base(id)}/${enc(emailId)}`, undefined, emailsSchema));
}

/** Sends now (no time) or sets the time it goes. Handing it to the store may take a moment. */
export function useSendEmail(id: string) {
  return useEmailsChange(id, ({ emailId, sendAt }: { emailId: string; sendAt?: string }) =>
    apiSend("POST", `${base(id)}/${enc(emailId)}/send`, sendAt ? { send_at: sendAt } : {}, emailsSchema, { timeoutMs: 35_000 }),
  );
}

export function useCallBackEmail(id: string) {
  return useEmailsChange(id, (emailId: string) => apiSend("POST", `${base(id)}/${enc(emailId)}/call-back`, undefined, emailsSchema));
}

export function useStopEmail(id: string) {
  return useEmailsChange(id, (emailId: string) => apiSend("POST", `${base(id)}/${enc(emailId)}/stop`, undefined, emailsSchema, { timeoutMs: 35_000 }));
}

/** Sends the draft to the signed in member's own address; the request holds no address. */
export function useTestEmail(id: string) {
  return useMutation({ mutationFn: (draft: EmailInput) => apiSend("POST", `${base(id)}/test`, draft, testSchema, { timeoutMs: 35_000 }) });
}

export function useSendLog(id: string, emailId: string | null, page: number) {
  return useQuery({
    queryKey: emailKeys.log(id, emailId ?? "", page),
    queryFn: ({ signal }) => apiGet(`${base(id)}/${enc(emailId ?? "")}/log?page=${page}`, logSchema, signal),
    placeholderData: (previous) => previous,
    enabled: emailId !== null,
  });
}

/** The campaign's people with their numbers, for WhatsApp by hand. Asks for a fresh code first. */
export function useDownloadPeople(id: string) {
  return useMutation({ mutationFn: async (format: DownloadFormat) => saveDownload(await apiDownload(`/v1/campaigns/${enc(id)}/people/export?format=${format}`)) });
}

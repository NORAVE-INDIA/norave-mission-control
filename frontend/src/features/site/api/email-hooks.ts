"use client";

import { useMutation } from "@tanstack/react-query";

import { apiSend } from "@/lib/api/client";

import { emailPreviewSchema, emailTestSchema } from "./schemas";

export type EmailDraft = { kind: string; subject: string; body: string };

/** The email as a customer would see it, with sample details. Nothing is saved or sent. */
export function previewEmail(draft: EmailDraft, signal: AbortSignal) {
  return apiSend("POST", "/v1/site/emails/preview", draft, emailPreviewSchema, { signal });
}

/** Sends the draft with sample details to the signed in person's own address. The request holds no address. */
export function useSendEmailTest() {
  return useMutation({ mutationFn: (draft: EmailDraft) => apiSend("POST", "/v1/site/emails/test", draft, emailTestSchema) });
}

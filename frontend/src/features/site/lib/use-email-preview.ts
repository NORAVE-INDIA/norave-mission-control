"use client";

import { useEffect, useRef, useState } from "react";

import { ApiError } from "@/lib/api/client";

import { previewEmail, type EmailDraft } from "../api/email-hooks";

export type EmailPreviewData = { subject: string; html: string };
/** Asks the server for the email as it is sent. The site's emails by default; a campaign's emails pass their own (15d). */
export type PreviewFetcher<D> = (draft: D, signal: AbortSignal) => Promise<EmailPreviewData>;
type State = { data: EmailPreviewData | null; loading: boolean; note: string | null };

/** How long typing must pause before the preview asks again. */
export const PREVIEW_DELAY_MS = 400;

/**
 * The email as a customer would see it, for the words being typed. It waits for a pause in typing, drops an
 * answer that is already out of date, and keeps the last good preview when the words are not good yet (or the
 * server asks for a pause), so the preview never blinks to an error while someone types. `ready` is false while
 * the words fail the checks on this page, so nothing obviously wrong is sent.
 */
export function useEmailPreview<D extends object = EmailDraft>(draft: D, ready: boolean, fetcher: PreviewFetcher<D> = previewEmail as unknown as PreviewFetcher<D>): State {
  const [state, setState] = useState<State>({ data: null, loading: true, note: null });
  const hasData = useRef(false);
  // The draft's words decide when to ask again, not the object, which is new on every render.
  const key = JSON.stringify(draft);
  const latest = useRef({ draft, fetcher });
  useEffect(() => {
    latest.current = { draft, fetcher };
  });
  useEffect(() => {
    if (!ready) return;
    const ctrl = new AbortController();
    const timer = setTimeout(
      () => {
        setState((s) => ({ ...s, loading: true }));
        latest.current
          .fetcher(latest.current.draft, ctrl.signal)
          .then((d) => {
            hasData.current = true;
            setState({ data: { subject: d.subject, html: d.html }, loading: false, note: null });
          })
          .catch((e: unknown) => {
            if (ctrl.signal.aborted) return;
            const note = e instanceof ApiError && e.status === 429 ? "Too many previews in a minute. Keep typing to refresh it." : e instanceof ApiError && e.status === 422 ? e.message : "The preview could not be made right now.";
            setState((s) => ({ ...s, loading: false, note }));
          });
      },
      hasData.current ? PREVIEW_DELAY_MS : 0,
    );
    return () => {
      clearTimeout(timer);
      ctrl.abort();
    };
  }, [key, ready]);
  return ready ? state : { ...state, loading: false, note: "Fix the marked fields to see the preview update." };
}

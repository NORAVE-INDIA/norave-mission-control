"use client";

import { useEffect, useRef, useState } from "react";

import { ApiError } from "@/lib/api/client";

import { previewEmail, type EmailDraft } from "../api/email-hooks";

export type EmailPreviewData = { subject: string; html: string };
type State = { data: EmailPreviewData | null; loading: boolean; note: string | null };

/** How long typing must pause before the preview asks again. */
export const PREVIEW_DELAY_MS = 400;

/**
 * The email as a customer would see it, for the words being typed. It waits for a pause in typing, drops an
 * answer that is already out of date, and keeps the last good preview when the words are not good yet (or the
 * server asks for a pause), so the preview never blinks to an error while someone types. `ready` is false while
 * the words fail the checks on this page, so nothing obviously wrong is sent.
 */
export function useEmailPreview(draft: EmailDraft, ready: boolean): State {
  const [state, setState] = useState<State>({ data: null, loading: true, note: null });
  const hasData = useRef(false);
  const { kind, subject, body } = draft;
  useEffect(() => {
    if (!ready) return;
    const ctrl = new AbortController();
    const timer = setTimeout(
      () => {
        setState((s) => ({ ...s, loading: true }));
        previewEmail({ kind, subject, body }, ctrl.signal)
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
  }, [kind, subject, body, ready]);
  return ready ? state : { ...state, loading: false, note: "Fix the marked fields to see the preview update." };
}

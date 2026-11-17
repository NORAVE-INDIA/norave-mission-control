"use client";

import { useMemo, useState } from "react";

import type { Site } from "../api/schemas";
import { sameEmails, toEmailsBody, toEmailsForm, validateEmails, type EmailErrors, type EmailValues } from "./emails-form";

/**
 * Everything the Emails card keeps in the site editor, so the editor itself only wires it in: the words, what
 * the form was loaded or saved from, the server's refusals and the checks. A save sends the emails only when
 * they changed, so an unrelated save is never held up by them.
 */
export function useEmailsSection(site: Site, canEdit: boolean) {
  const server = useMemo(() => toEmailsForm(site), [site]);
  const [base, setBase] = useState<EmailValues>(server);
  const [values, setValues] = useState<EmailValues>(server);
  const [api, setApi] = useState<EmailErrors>({});
  const [attempted, setAttempted] = useState(false);
  const dirty = canEdit && !sameEmails(values, base);
  if (!dirty && !sameEmails(server, base)) {
    // Syncing to a newer server copy while the form is untouched, so there is nothing of the person's to lose.
    setBase(server);
    setValues(server);
  }
  const live = validateEmails(values, site.email_kinds);
  // Before the first Save a field that is only empty is not nagged about; a real mistake shows at once.
  const shown: EmailErrors = { ...(attempted ? live : Object.fromEntries(Object.entries(live).filter(([, m]) => !m.startsWith("Write ")))), ...api };
  return {
    values,
    dirty,
    errors: shown,
    // Only wording being changed can hold a save up; a published wording that today's checks refuse never blocks
    // an unrelated edit (sending falls back to the default wording for it).
    invalid: dirty && Object.keys(live).length > 0,
    kinds: site.email_kinds,
    change: (next: EmailValues) => {
      const changed = Object.keys(next).filter((k) => next[k]?.subject !== values[k]?.subject || next[k]?.body !== values[k]?.body);
      setValues(next);
      setApi((a) => Object.fromEntries(Object.entries(a).filter(([field]) => !changed.some((k) => field.startsWith(`emails.${k}.`)))));
    },
    /** The part of a save body for the emails, nothing when they did not change. */
    body: () => (dirty ? { emails: toEmailsBody(values) } : {}),
    attempt: () => setAttempted(true),
    refused: (fields: EmailErrors) => setApi(fields),
    clearErrors: () => setApi({}),
    reset: (s: Site) => {
      const next = toEmailsForm(s);
      setBase(next);
      setValues(next);
      setAttempted(false);
    },
    discard: () => {
      setValues(base);
      setApi({});
      setAttempted(false);
    },
  };
}

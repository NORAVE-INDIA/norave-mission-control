"use client";

import { useMemo, useRef, useState } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { LetterCount } from "@/components/shared/letter-count";
import { MarkdownEditor } from "@/components/shared/markdown-editor";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { EmailPreview } from "@/features/site/components/email-preview";
import { type PreviewFetcher, useEmailPreview } from "@/features/site/lib/use-email-preview";
import { ApiError, errorMessage } from "@/lib/api/client";
import { insertAtCursor } from "@/lib/insert-at-cursor";

import { type CampaignEmail, EMAIL_LIMITS, type EmailInput, previewCampaignEmail, useSaveEmail, useTestEmail } from "../api/emails";

/** A detail the store fills in for each email, offered as a chip. */
export type Detail = { label: string; token: string };
export const FIRST_NAME: Detail = { label: "First name", token: "{first_name}" };
const CHIP =
  "inline-flex min-h-11 items-center rounded-md border border-border bg-background px-3 text-sm text-foreground transition-[background-color,transform] duration-150 ease-out hover:bg-surface-strong focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none active:scale-[0.97] disabled:pointer-events-none disabled:opacity-50 sm:min-h-8 sm:px-2.5";

function inputOf(e: CampaignEmail): EmailInput {
  return { subject: e.subject, body: e.body, button_label: e.button_label, button_path: e.button_path };
}

function trimmed(d: EmailInput): EmailInput {
  return { subject: d.subject.trim(), body: d.body.trim(), button_label: d.button_label.trim(), button_path: d.button_path.trim() };
}

/** What can be told before asking the server, by field; the server checks everything again. */
export function checkDraft(d: EmailInput, productPage = false): Record<string, string> {
  const t = trimmed(productPage ? { ...d, button_path: "" } : d);
  const bad: Record<string, string> = {};
  if (!t.subject) bad.subject = "Write a subject.";
  else if ([...t.subject].length > EMAIL_LIMITS.subject) bad.subject = `Keep the subject to ${EMAIL_LIMITS.subject} letters or fewer.`;
  if (!t.body) bad.body = "Write the email.";
  else if ([...t.body].length > EMAIL_LIMITS.body) bad.body = `Keep the email to ${EMAIL_LIMITS.body} letters or fewer.`;
  if (productPage) {
    if (!t.button_label) bad.button_label = "Name the button. It opens the product's page.";
    return bad;
  }
  if (t.button_label && !t.button_path) bad.button_path = "Add the store page the button opens, like /shop.";
  if (t.button_path && !t.button_label) bad.button_label = "Name the button, or clear its page for an email with no button.";
  if (t.button_path && !/^\/([^/\\]|$)/.test(t.button_path)) bad.button_path = "Use a page of the store that starts with one /, like /products/the-ranger.";
  return bad;
}

/** Saving, as the editor needs it: the words go to the caller, which says when they are saved. */
export type EditorSave = { pending: boolean; error: unknown; reset: () => void; run: (draft: EmailInput, done: () => void, settled: () => void) => void };
/** The test to the member's own address. */
export type EditorTest = {
  pending: boolean;
  error: unknown;
  sentTo: string | null;
  tested: EmailInput | null;
  reset: () => void;
  run: (draft: EmailInput) => void;
};

type EditorProps = {
  /** Unique on the page, for the fields' ids. */
  id: string;
  heading: string;
  initial: EmailInput;
  defaults: EmailInput;
  /** The details the store fills in, offered as chips. */
  details: readonly Detail[];
  /** The button opens the product's page, so only its words are written. */
  productPage?: boolean;
  /** The AI menu's server key, like "campaign.email" (".subject" and ".body" are added). */
  ai: string;
  bodyHint: string;
  previewTitle: string;
  fetcher: PreviewFetcher<EmailInput>;
  save: EditorSave;
  saveLabel: string;
  test: EditorTest;
  onClose: () => void;
};

/**
 * Writing one email to shoppers (15d, 15f): its subject, its words with the details the store fills in, one button, the
 * default words to start from or go back to, AI help, a test to the member's own address and the email as shoppers get it.
 */
export function EmailEditor({ id, heading, initial, defaults, details, productPage = false, ai: aiKey, bodyHint, previewTitle, fetcher, save, saveLabel, test, onClose }: EditorProps) {
  const [draft, setDraft] = useState<EmailInput>(initial);
  const subjectRef = useRef<HTMLInputElement | null>(null);
  const bodyInsert = useRef<((text: string) => void) | null>(null);
  const last = useRef<"subject" | "body">("body");
  const saving = useRef(false);
  const local = checkDraft(draft, productPage);
  const server = save.error instanceof ApiError ? (save.error.fields ?? {}) : test.error instanceof ApiError ? (test.error.fields ?? {}) : {};
  const fields = { ...server, ...local };
  const ready = Object.keys(local).length === 0;
  const preview = useEmailPreview(trimmed(draft), ready, fetcher);
  const locked = save.pending;
  const ids = { subject: `email-${id}-subject`, body: `email-${id}-body`, label: `email-${id}-label`, path: `email-${id}-path` };

  const set = <K extends keyof EmailInput>(k: K, v: EmailInput[K]) => {
    if (save.error) save.reset();
    if (test.error) test.reset();
    setDraft((d) => ({ ...d, [k]: v }));
  };
  const restore = (k: keyof EmailInput) => ({ value: defaults[k], current: draft[k], onRestore: (v: string) => set(k, v), disabled: locked });
  const ai = (k: "subject" | "body") => ({ field: `${aiKey}.${k}`, value: draft[k], onChange: (v: string) => set(k, v), disabled: locked });
  const fill = (token: string) => {
    if (last.current === "subject" && subjectRef.current) insertAtCursor(subjectRef.current, token, (v) => set("subject", v));
    else bodyInsert.current?.(token);
  };
  const submit = () => {
    if (saving.current || !ready) return;
    saving.current = true;
    save.run(trimmed(draft), onClose, () => void (saving.current = false));
  };
  const sameAsTested = test.sentTo !== null && JSON.stringify(test.tested) === JSON.stringify(trimmed(draft));

  return (
    <section aria-labelledby={`email-${id}-title`} className="grid gap-5 border border-border p-3 sm:p-4">
      <h4 id={`email-${id}-title`} className="font-display text-base leading-snug">
        {heading}
      </h4>
      <FormField
        id={ids.subject}
        label="Subject"
        error={fields.subject}
        restore={restore("subject")}
        ai={ai("subject")}
        hint={
          <>
            The line in the shopper&apos;s inbox. <LetterCount n={[...draft.subject.trim()].length} max={EMAIL_LIMITS.subject} />
          </>
        }
      >
        <Input
          {...fieldProps(ids.subject, fields.subject, true)}
          ref={subjectRef}
          value={draft.subject}
          disabled={locked}
          autoComplete="off"
          onFocus={() => void (last.current = "subject")}
          onChange={(e) => set("subject", e.target.value.replace(/[\r\n]+/g, " "))}
          className="h-11 text-base sm:h-9 sm:text-sm"
        />
      </FormField>
      <div className="grid gap-2">
        <div role="group" aria-label="Fill in details" className="flex flex-wrap items-center gap-2">
          <span className="text-xs text-muted-foreground">Fill in</span>
          {details.map((d) => (
            <button key={d.token} type="button" disabled={locked} onMouseDown={(e) => e.preventDefault()} onClick={() => fill(d.token)} title={d.token} className={CHIP}>
              {d.label}
            </button>
          ))}
        </div>
        <FormField
          id={ids.body}
          label="Email"
          error={fields.body}
          restore={restore("body")}
          ai={ai("body")}
          hint={
            <>
              {bodyHint} <LetterCount n={[...draft.body.trim()].length} max={EMAIL_LIMITS.body} />
            </>
          }
        >
          <MarkdownEditor
            kind="text"
            name="email"
            preview={false}
            rows={9}
            value={draft.body}
            disabled={locked}
            field={fieldProps(ids.body, fields.body, true)}
            insertRef={bodyInsert}
            onFocus={() => void (last.current = "body")}
            onChange={(v) => set("body", v)}
          />
        </FormField>
      </div>
      <div className="grid gap-5 sm:grid-cols-2">
        <FormField
          id={ids.label}
          label="Button"
          error={fields.button_label}
          restore={restore("button_label")}
          hint={productPage ? "It opens the product's page." : "Leave both empty for an email with no button."}
        >
          <Input {...fieldProps(ids.label, fields.button_label, true)} value={draft.button_label} maxLength={EMAIL_LIMITS.buttonLabel} disabled={locked} onChange={(e) => set("button_label", e.target.value)} className="h-11 sm:h-9" />
        </FormField>
        {productPage ? null : (
          <FormField id={ids.path} label="Opens" error={fields.button_path} restore={restore("button_path")} hint="A store page, like /shop.">
            <Input {...fieldProps(ids.path, fields.button_path, true)} value={draft.button_path} maxLength={EMAIL_LIMITS.buttonPath} disabled={locked} placeholder="/shop" onChange={(e) => set("button_path", e.target.value)} className="h-11 font-mono sm:h-9" />
          </FormField>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <Button type="button" className="h-11 px-4 sm:h-9" disabled={locked || !ready} onClick={submit}>
          {save.pending ? "Saving" : saveLabel}
        </Button>
        <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={locked} onClick={onClose}>
          Cancel
        </Button>
        <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={locked || test.pending || !ready} onClick={() => test.run(trimmed(draft))}>
          {test.pending ? "Sending the test" : "Send me a test"}
        </Button>
      </div>
      <div aria-live="polite" className="empty:hidden">
        {sameAsTested ? <p role="status" className="text-sm">Test sent to {test.sentTo}. It shows your own first name.</p> : null}
        {test.error && Object.keys(server).length === 0 ? <p role="alert" className="text-sm text-danger">{errorMessage(test.error)}</p> : null}
        {save.error && Object.keys(server).length === 0 ? <p role="alert" className="text-sm text-danger">{errorMessage(save.error)}</p> : null}
      </div>

      <EmailPreview title={previewTitle} data={preview.data} loading={preview.loading} note={preview.note} />
    </section>
  );
}

type Props = {
  campaignId: string;
  /** The draft being changed, or null for a new email. */
  email: CampaignEmail | null;
  defaults: EmailInput;
  onClose: () => void;
};

const CAMPAIGN_DETAILS = [FIRST_NAME] as const;

/** Writing one campaign email (15d). Saving keeps it a draft; sending is on the list. */
export function CampaignEmailEditor({ campaignId, email, defaults, onClose }: Props) {
  const save = useSaveEmail(campaignId);
  const test = useTestEmail(campaignId);
  const fetcher = useMemo(() => previewCampaignEmail(campaignId), [campaignId]);
  return (
    <EmailEditor
      id={email?.id ?? "new"}
      heading={email ? "Change the email" : "New email"}
      initial={email ? inputOf(email) : defaults}
      defaults={defaults}
      details={CAMPAIGN_DETAILS}
      ai="campaign.email"
      bodyHint="Bold, italic, links and lists work. Each shopper sees their own first name."
      previewTitle="Campaign email"
      fetcher={fetcher}
      save={{
        pending: save.isPending,
        error: save.error,
        reset: save.reset,
        run: (draft, done, settled) => save.mutate({ ...draft, emailId: email?.id }, { onSuccess: done, onSettled: settled }),
      }}
      saveLabel="Save email"
      test={{ pending: test.isPending, error: test.error, sentTo: test.isSuccess ? test.data.sent_to : null, tested: test.variables ?? null, reset: test.reset, run: test.mutate }}
      onClose={onClose}
    />
  );
}

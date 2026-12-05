"use client";

import { Mail, RotateCcw, Send } from "lucide-react";
import { useId, useRef, useState } from "react";

import { TitleIcon } from "@/components/shared/title-icon";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { LetterCount } from "@/components/shared/letter-count";
import { MarkdownEditor } from "@/components/shared/markdown-editor";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";
import { insertAtCursor } from "@/lib/insert-at-cursor";

import { useSendEmailTest } from "../api/email-hooks";
import type { EmailKind } from "../api/schemas";
import { EMAIL_MAX, defaultsOf, emailLetters, isDefault, validateEmails, type EmailErrors } from "../lib/emails-form";
import { useEmailPreview } from "../lib/use-email-preview";
import { EmailPreview } from "./email-preview";

type Props = {
  kind: EmailKind;
  value: { subject: string; body: string };
  errors: EmailErrors;
  disabled: boolean;
  onChange: (next: { subject: string; body: string }) => void;
};

const CHIP =
  "inline-flex min-h-11 items-center rounded-md border border-border bg-background px-3 text-sm text-foreground transition-[background-color,transform] duration-150 ease-out hover:bg-surface-strong focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none active:scale-[0.97] disabled:pointer-events-none disabled:opacity-50 sm:min-h-8 sm:px-2.5";

/** What a failed test says, in plain words. */
function testMessage(e: unknown): string {
  if (e instanceof ApiError && e.status === 429) return e.message;
  return errorMessage(e);
}

/**
 * One customer email: when it is sent, its subject and body, buttons that fill in a detail where the cursor is,
 * a way back to the default wording, a test to the signed in person and the preview of the real email.
 */
export function EmailCard({ kind, value, errors, disabled, onChange }: Props) {
  const ids = { subject: useId(), body: useId() };
  const subjectRef = useRef<HTMLInputElement | null>(null);
  const bodyInsert = useRef<((text: string) => void) | null>(null);
  // The box used last gets the detail; the body until a box has been used.
  const last = useRef<"subject" | "body">("body");
  const [confirmReset, setConfirmReset] = useState(false);
  const test = useSendEmailTest();
  const subjectKey = `emails.${kind.key}.subject`;
  const bodyKey = `emails.${kind.key}.body`;
  const local = validateEmails({ [kind.key]: value }, [kind]);
  const preview = useEmailPreview({ kind: kind.key, subject: value.subject.trim(), body: value.body.trim() }, Object.keys(local).length === 0);

  const fill = (name: string) => {
    const text = `{${name}}`;
    if (last.current === "subject" && subjectRef.current) insertAtCursor(subjectRef.current, text, (subject) => onChange({ ...value, subject }));
    else bodyInsert.current?.(text);
  };
  const sendTest = () => {
    test.reset();
    test.mutate({ kind: kind.key, subject: value.subject.trim(), body: value.body.trim() });
  };

  return (
    <article aria-labelledby={`${ids.subject}-title`} className="grid gap-5">
      <header className="grid gap-1">
        <h3 id={`${ids.subject}-title`} className="flex items-center gap-2 font-display text-base leading-snug text-foreground"><TitleIcon icon={Mail} />{kind.title}</h3>
        <p className="text-sm text-muted-foreground">{kind.when}</p>
        <p className="text-sm text-muted-foreground">Customers get the published wording. Save and publish to change it.</p>
      </header>

      <FormField id={ids.subject} label="Subject" error={errors[subjectKey]} hint={<>The line in the customer&apos;s inbox. <LetterCount n={emailLetters(value.subject, kind, "subject")} max={EMAIL_MAX.subject} /></>}>
        <Input
          {...fieldProps(ids.subject, errors[subjectKey], true)}
          ref={subjectRef}
          data-site-field={subjectKey}
          value={value.subject}
          disabled={disabled}
          autoComplete="off"
          onFocus={() => void (last.current = "subject")}
          onChange={(e) => onChange({ ...value, subject: e.target.value.replace(/[\r\n]+/g, " ") })}
          className="h-11 text-base sm:h-9 sm:text-sm"
        />
      </FormField>

      <div className="grid gap-2">
        <div role="group" aria-label="Fill in details" className="flex flex-wrap items-center gap-2">
          <span className="text-xs text-muted-foreground">Fill in</span>
          {kind.placeholders.map((p) => (
            <button
              key={p.name}
              type="button"
              disabled={disabled}
              // Keeps the cursor and selection in the box while the button is pressed.
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => fill(p.name)}
              title={`{${p.name}}`}
              className={CHIP}
            >
              {p.label}
            </button>
          ))}
        </div>
        <FormField id={ids.body} label="Body" error={errors[bodyKey]} hint={<>Bold, italic, links and lists work. A new line is a new line in the email. <LetterCount n={emailLetters(value.body, kind, "body")} max={EMAIL_MAX.body} /></>}>
          <MarkdownEditor
            kind="text"
            name="email"
            preview={false}
            rows={9}
            value={value.body}
            disabled={disabled}
            field={fieldProps(ids.body, errors[bodyKey], true)}
            dataField={bodyKey}
            insertRef={bodyInsert}
            onFocus={() => void (last.current = "body")}
            onChange={(body) => onChange({ ...value, body })}
          />
        </FormField>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={disabled || isDefault(kind, value)} onClick={() => setConfirmReset(true)}>
          <RotateCcw aria-hidden strokeWidth={1.5} />
          Reset to default
        </Button>
        <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={disabled || test.isPending || Object.keys(local).length > 0} onClick={sendTest}>
          <Send aria-hidden strokeWidth={1.5} />
          {test.isPending ? "Sending the test" : "Send me a test"}
        </Button>
      </div>
      <div aria-live="polite" className="empty:hidden">
        {test.isSuccess && test.variables?.subject === value.subject.trim() && test.variables?.body === value.body.trim() ? <p role="status" className="text-sm text-foreground">Test sent to {test.data.sent_to}. It uses sample details.</p> : null}
        {test.isError ? <p role="alert" className="text-sm text-danger">{testMessage(test.error)}</p> : null}
      </div>

      <EmailPreview title={kind.title} data={preview.data} loading={preview.loading} note={preview.note} />

      <ConfirmDialog
        open={confirmReset}
        onOpenChange={setConfirmReset}
        title="Go back to the default wording?"
        description={`This replaces what you wrote in the ${kind.title.toLowerCase()} with the wording NORAVÉ started with. Discard in the bar before saving brings your saved wording back.`}
        confirmLabel="Reset"
        onConfirm={() => {
          onChange(defaultsOf(kind));
          setConfirmReset(false);
        }}
      />
    </article>
  );
}

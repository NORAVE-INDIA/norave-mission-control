"use client";

import { useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { aiFor } from "@/components/shared/ai-words";
import { restoreFor } from "@/components/shared/restore-default";
import { MarkdownEditor } from "@/components/shared/markdown-editor";
import { Input } from "@/components/ui/input";
import { checkMarkdown } from "@/lib/markdown";

import { NOTIFY_BUTTON_MAX, NOTIFY_DONE_MAX, NOTIFY_LINE_MAX, type NotifyErrors, type NotifyValues } from "../lib/notify-form";

type Props = { values: NotifyValues; errors: NotifyErrors; disabled: boolean; onChange: (next: NotifyValues) => void; defaults?: NotifyValues; canRestore?: boolean };

/** The Notify me words: the button, the line about how the details are used, and the thank you line. */
export function NotifyFields({ values, errors, disabled, onChange, defaults, canRestore = false }: Props) {
  const ids = { button: useId(), line: useId(), done: useId() };
  const r = restoreFor(defaults, values, (k, v) => onChange({ ...values, [k]: v }), { canRestore, disabled, blankIsDefault: true });
  const a = aiFor("site", values, (k, v) => onChange({ ...values, [k]: v }), { canEdit: canRestore, disabled });
  const letters = checkMarkdown(values.line, "text").visible;
  return (
    <div className="grid gap-5">
      <FormField id={ids.button} restore={r("button")} ai={a("button", "site.notify.button")} label="Button" error={errors["notify.button"]} hint={`${values.button.trim().length} of ${NOTIFY_BUTTON_MAX}`}>
        <Input {...fieldProps(ids.button, errors["notify.button"], true)} data-site-field="notifyButton" value={values.button} disabled={disabled} placeholder={defaults?.button} onChange={(e) => onChange({ ...values, button: e.target.value })} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
      <FormField
        id={ids.line}
        restore={r("line")} ai={a("line", "site.notify.line")}
        label="How the details are used"
        error={errors["notify.line"]}
        hint={
          <span className={letters > NOTIFY_LINE_MAX ? "text-danger tabular-nums" : "tabular-nums"}>
            {letters} of {NOTIFY_LINE_MAX}
          </span>
        }
      >
        <MarkdownEditor kind="text" name="notify" field={fieldProps(ids.line, errors["notify.line"], true)} dataField="notify" value={values.line} disabled={disabled} rows={3} placeholder={defaults?.line} onChange={(line) => onChange({ ...values, line })} />
      </FormField>
      <FormField id={ids.done} restore={r("done")} ai={a("done", "site.notify.done")} label="Thank you line" error={errors["notify.done"]} hint={`${values.done.trim().length} of ${NOTIFY_DONE_MAX}`}>
        <Input {...fieldProps(ids.done, errors["notify.done"], true)} data-site-field="notifyDone" value={values.done} disabled={disabled} placeholder={defaults?.done} onChange={(e) => onChange({ ...values, done: e.target.value })} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
      <p className="text-sm text-muted-foreground">Leave a box empty to use the words the store already has, shown faintly inside it.</p>
    </div>
  );
}

"use client";

import { useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { MarkdownEditor } from "@/components/shared/markdown-editor";
import { Input } from "@/components/ui/input";
import { checkMarkdown } from "@/lib/markdown";

import { NOTIFY_BUTTON_MAX, NOTIFY_DEFAULTS, NOTIFY_DONE_MAX, NOTIFY_LINE_MAX, type NotifyErrors, type NotifyValues } from "../lib/notify-form";

type Props = { values: NotifyValues; errors: NotifyErrors; disabled: boolean; onChange: (next: NotifyValues) => void };

/** The Notify me words: the button, the line about how the details are used, and the thank you line. */
export function NotifyFields({ values, errors, disabled, onChange }: Props) {
  const ids = { button: useId(), line: useId(), done: useId() };
  const letters = checkMarkdown(values.line, "text").visible;
  return (
    <div className="grid gap-5">
      <FormField id={ids.button} label="Button" error={errors["notify.button"]} hint={`${values.button.trim().length} of ${NOTIFY_BUTTON_MAX}`}>
        <Input {...fieldProps(ids.button, errors["notify.button"], true)} data-site-field="notifyButton" value={values.button} disabled={disabled} placeholder={NOTIFY_DEFAULTS.button} onChange={(e) => onChange({ ...values, button: e.target.value })} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
      <FormField
        id={ids.line}
        label="How the details are used"
        error={errors["notify.line"]}
        hint={
          <span className={letters > NOTIFY_LINE_MAX ? "text-danger tabular-nums" : "tabular-nums"}>
            {letters} of {NOTIFY_LINE_MAX}
          </span>
        }
      >
        <MarkdownEditor kind="text" name="notify" field={fieldProps(ids.line, errors["notify.line"], true)} dataField="notify" value={values.line} disabled={disabled} rows={3} placeholder={NOTIFY_DEFAULTS.line} onChange={(line) => onChange({ ...values, line })} />
      </FormField>
      <FormField id={ids.done} label="Thank you line" error={errors["notify.done"]} hint={`${values.done.trim().length} of ${NOTIFY_DONE_MAX}`}>
        <Input {...fieldProps(ids.done, errors["notify.done"], true)} data-site-field="notifyDone" value={values.done} disabled={disabled} placeholder={NOTIFY_DEFAULTS.done} onChange={(e) => onChange({ ...values, done: e.target.value })} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
      <p className="text-sm text-muted-foreground">Leave a box empty to use the words the store already has, shown faintly inside it.</p>
    </div>
  );
}

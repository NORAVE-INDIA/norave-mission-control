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

/** The two places the words are used, each with its button, its line on how the details are used and its thank you line. */
const GROUPS = [
  {
    title: "A piece that is not open yet",
    button: { key: "button", label: "Button", field: "notifyButton" },
    line: { key: "line", label: "How the details are used", field: "notify" },
    done: { key: "done", label: "Thank you line", field: "notifyDone" },
  },
  {
    title: "A size that is sold out",
    button: { key: "size_button", label: "Button on a sold out size", field: "notifySizeButton" },
    line: { key: "size_line", label: "How the details are used, for a sold out size", field: "notifySize" },
    done: { key: "size_done", label: "Thank you line for a sold out size", field: "notifySizeDone" },
  },
] as const;

/** The Notify me words: for a piece that is not open yet, and for a size that is sold out (G3). */
export function NotifyFields({ values, errors, disabled, onChange, defaults, canRestore = false }: Props) {
  const id = useId();
  const r = restoreFor(defaults, values, (k, v) => onChange({ ...values, [k]: v }), { canRestore, disabled, blankIsDefault: true });
  const a = aiFor("site", values, (k, v) => onChange({ ...values, [k]: v }), { canEdit: canRestore, disabled });
  const short = ({ key, label, field }: { key: keyof NotifyValues; label: string; field: string }, max: number) => (
    <FormField id={`${id}-${key}`} restore={r(key)} ai={a(key, `site.notify.${key}`)} label={label} error={errors[`notify.${key}`]} hint={`${values[key].trim().length} of ${max}`}>
      <Input {...fieldProps(`${id}-${key}`, errors[`notify.${key}`], true)} data-site-field={field} value={values[key]} disabled={disabled} placeholder={defaults?.[key]} onChange={(e) => onChange({ ...values, [key]: e.target.value })} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
    </FormField>
  );
  return (
    <div className="grid gap-8">
      {GROUPS.map(({ title, button, line, done }) => {
        const letters = checkMarkdown(values[line.key], "text").visible;
        return (
          <div key={title} role="group" aria-labelledby={`${id}-${line.key}-title`} className="grid gap-5">
            <h3 id={`${id}-${line.key}-title`} className="text-sm font-medium text-foreground">{title}</h3>
            {short(button, NOTIFY_BUTTON_MAX)}
            <FormField
              id={`${id}-${line.key}`}
              restore={r(line.key)} ai={a(line.key, `site.notify.${line.key}`)}
              label={line.label}
              error={errors[`notify.${line.key}`]}
              hint={
                <span className={letters > NOTIFY_LINE_MAX ? "text-danger tabular-nums" : "tabular-nums"}>
                  {letters} of {NOTIFY_LINE_MAX}
                </span>
              }
            >
              <MarkdownEditor kind="text" name="notify" field={fieldProps(`${id}-${line.key}`, errors[`notify.${line.key}`], true)} dataField={line.field} value={values[line.key]} disabled={disabled} rows={3} placeholder={defaults?.[line.key]} onChange={(next) => onChange({ ...values, [line.key]: next })} />
            </FormField>
            {short(done, NOTIFY_DONE_MAX)}
          </div>
        );
      })}
      <p className="text-sm text-muted-foreground">Leave a box empty to use the words the store already has, shown faintly inside it.</p>
    </div>
  );
}

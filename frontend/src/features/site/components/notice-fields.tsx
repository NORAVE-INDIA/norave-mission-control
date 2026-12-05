"use client";

import { useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { aiFor } from "@/components/shared/ai-words";
import { restoreFor } from "@/components/shared/restore-default";
import { MarkdownEditor } from "@/components/shared/markdown-editor";
import { Input } from "@/components/ui/input";
import { checkMarkdown } from "@/lib/markdown";

import { NOTICE_LABEL_MAX, NOTICE_TEXT_MAX, type NoticeErrors, type NoticeValues } from "../lib/notice-form";

type Props = { values: NoticeValues; errors: NoticeErrors; disabled: boolean; onChange: (next: NoticeValues) => void; defaults?: NoticeValues; canRestore?: boolean };

/** The notice that asks shoppers to allow counting visits: its sentence and the words on its two buttons. */
export function NoticeFields({ values, errors, disabled, onChange, defaults, canRestore = false }: Props) {
  const ids = { text: useId(), allow: useId(), day: useId() };
  const r = restoreFor(defaults, values, (k, v) => onChange({ ...values, [k]: v }), { canRestore, disabled, blankIsDefault: true });
  const a = aiFor("site", values, (k, v) => onChange({ ...values, [k]: v }), { canEdit: canRestore, disabled });
  const letters = checkMarkdown(values.text, "text").visible;
  return (
    <div className="grid gap-5">
      <FormField
        id={ids.text}
        restore={r("text")} ai={a("text", "site.notice")}
        label="Sentence"
        error={errors["notice.text"]}
        hint={
          <span className={letters > NOTICE_TEXT_MAX ? "text-danger tabular-nums" : "tabular-nums"}>
            {letters} of {NOTICE_TEXT_MAX}
          </span>
        }
      >
        <MarkdownEditor kind="text" name="notice" field={fieldProps(ids.text, errors["notice.text"], true)} dataField="notice" value={values.text} disabled={disabled} rows={3} placeholder={defaults?.text} onChange={(text) => onChange({ ...values, text })} />
      </FormField>
      <div className="grid gap-5 sm:grid-cols-2">
        <FormField id={ids.allow} restore={r("allow")} ai={a("allow", "site.notice.button")} label="Allow button" error={errors["notice.allow"]} hint={`${values.allow.trim().length} of ${NOTICE_LABEL_MAX}`}>
          <Input {...fieldProps(ids.allow, errors["notice.allow"], true)} data-site-field="noticeAllow" value={values.allow} disabled={disabled} placeholder={defaults?.allow} onChange={(e) => onChange({ ...values, allow: e.target.value })} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
        </FormField>
        <FormField id={ids.day} restore={r("day")} ai={a("day", "site.notice.button")} label="Only today button" error={errors["notice.day"]} hint={`${values.day.trim().length} of ${NOTICE_LABEL_MAX}`}>
          <Input {...fieldProps(ids.day, errors["notice.day"], true)} data-site-field="noticeDay" value={values.day} disabled={disabled} placeholder={defaults?.day} onChange={(e) => onChange({ ...values, day: e.target.value })} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
        </FormField>
      </div>
      <p className="text-sm text-muted-foreground">Leave a box empty to use the words the store already has, shown faintly inside it.</p>
    </div>
  );
}

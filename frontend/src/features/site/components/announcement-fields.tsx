"use client";

import { useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { MarkdownEditor } from "@/components/shared/markdown-editor";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { checkMarkdown } from "@/lib/markdown";

import { ANNOUNCEMENT_MAX, type AnnouncementErrors, type AnnouncementValues } from "../lib/announcement-form";

type Props = { values: AnnouncementValues; errors: AnnouncementErrors; disabled: boolean; onChange: (next: AnnouncementValues) => void };

/** The announcement bar: whether it shows, its one line and where it leads. */
export function AnnouncementFields({ values, errors, disabled, onChange }: Props) {
  const ids = { on: useId(), text: useId(), href: useId() };
  const letters = checkMarkdown(values.text, "line").visible;
  return (
    <div className="grid gap-5">
      <div className="flex min-h-11 items-center gap-3 sm:min-h-9">
        <Switch id={ids.on} checked={values.on} disabled={disabled} onCheckedChange={(on) => onChange({ ...values, on })} aria-label="Show the announcement bar on the store" />
        <label htmlFor={ids.on} className="text-sm text-pretty text-foreground">
          {values.on ? "Shown on every store page" : values.text.trim() ? "Hidden. The words are kept for later." : "Off"}
        </label>
      </div>
      <FormField
        id={ids.text}
        label="Line"
        error={errors["announcement.text"]}
        hint={
          <span className={letters > ANNOUNCEMENT_MAX ? "text-danger tabular-nums" : "tabular-nums"}>
            {letters} of {ANNOUNCEMENT_MAX}
          </span>
        }
      >
        <MarkdownEditor kind="line" name="announcement" field={fieldProps(ids.text, errors["announcement.text"], true)} dataField="announcement" value={values.text} disabled={disabled} placeholder="Free shipping on every order" onChange={(text) => onChange({ ...values, text })} />
      </FormField>
      <FormField id={ids.href} label="Goes to" error={errors["announcement.href"]} hint="Optional. A page like /products/classic-leather-belt, or an address starting with https://">
        <Input {...fieldProps(ids.href, errors["announcement.href"], true)} data-site-field="announcementHref" value={values.href} disabled={disabled} placeholder="/products/classic-leather-belt" onChange={(e) => onChange({ ...values, href: e.target.value })} autoComplete="off" inputMode="url" className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
    </div>
  );
}

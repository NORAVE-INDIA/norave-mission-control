"use client";

import { AppWindow, LogIn, MonitorSmartphone, Smartphone, type LucideIcon } from "lucide-react";
import { createElement, useId } from "react";

import { aiFor } from "@/components/shared/ai-words";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { restoreFor } from "@/components/shared/restore-default";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";

import type { App } from "../api/schemas";
import { APP_GROUPS } from "../lib/app-form";
import { letters, type BrandErrors } from "../lib/brand-form";

const ICONS: Record<(typeof APP_GROUPS)[number]["id"], LucideIcon> = { card: AppWindow, iphone: Smartphone, others: MonitorSmartphone, inside: LogIn };

type Props = { values: App; errors: BrandErrors; disabled: boolean; onChange: (next: App) => void; defaults?: App; canRestore?: boolean };

/** The Home Screen app card: whether the store offers it, and the words of the card, its steps and the footer link. */
export function AppFields({ values, errors, disabled, onChange, defaults, canRestore = false }: Props) {
  const base = useId();
  const set = (k: string, v: string) => onChange({ ...values, words: { ...values.words, [k]: v } });
  const r = restoreFor(defaults?.words, values.words, set, { canRestore, disabled, blankIsDefault: true });
  const a = aiFor("site.app", values.words, set, { canEdit: canRestore, disabled });
  return (
    <div className="grid gap-5">
      <div className="flex min-h-11 items-center gap-3 sm:min-h-9">
        <Switch id={`${base}-on`} data-site-field="app" checked={values.on} disabled={disabled} onCheckedChange={(on) => onChange({ ...values, on })} aria-label="Offer the Home Screen app on the store" />
        <label htmlFor={`${base}-on`} className="text-sm text-pretty text-foreground">
          {values.on ? "Shown to shoppers, with a link in the footer" : "Hidden. Icons already added keep working."}
        </label>
      </div>
      {errors.app ? <p role="alert" className="text-sm text-danger">{errors.app}</p> : null}
      {APP_GROUPS.map((g) => (
        <fieldset key={g.id} className="grid gap-5 border-t border-border pt-4 sm:grid-cols-2">
          <legend className="float-left flex w-full items-center gap-2 pb-1 text-[0.65rem] tracking-label text-muted-foreground uppercase col-span-full">
            {createElement(ICONS[g.id], { "aria-hidden": true, className: "size-3.5 shrink-0", strokeWidth: 1.5 })}
            {g.title}
          </legend>
          {g.words.map(({ key, max, label, hint, ai }) => {
            const id = `${base}-${key}`;
            const err = errors[`app.${key}`];
            const value = values.words[key] ?? "";
            return (
              <FormField key={key} id={id} restore={r(key)} ai={ai ? a(key) : undefined} label={label} error={err} hint={<>{hint} {letters(value)} of {max}</>}>
                {max > 60 ? (
                  // A sentence, so its box shows it in full, on a phone too; a typed line break becomes a space.
                  <Textarea {...fieldProps(id, err, true)} data-site-field={`app.${key}`} value={value} disabled={disabled} placeholder={defaults?.words[key]} rows={2} onChange={(e) => set(key, e.target.value.replace(/\s*\n\s*/g, " "))} className="min-h-16 text-base sm:text-sm" />
                ) : (
                  <Input {...fieldProps(id, err, true)} data-site-field={`app.${key}`} value={value} disabled={disabled} placeholder={defaults?.words[key]} onChange={(e) => set(key, e.target.value)} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
                )}
              </FormField>
            );
          })}
        </fieldset>
      ))}
      <p className="text-sm text-muted-foreground">Leave a box empty to use the words shown faintly inside it. The steps copy the names on the phone&apos;s own buttons, so change them only when a phone does.</p>
    </div>
  );
}

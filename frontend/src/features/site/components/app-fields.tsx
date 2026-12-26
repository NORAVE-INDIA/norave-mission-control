"use client";

import { AppWindow, ChevronDown, LogIn, MonitorSmartphone, Smartphone, type LucideIcon } from "lucide-react";
import { createElement, useId, useState } from "react";

import { aiFor } from "@/components/shared/ai-words";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { restoreFor } from "@/components/shared/restore-default";
import { Reveal } from "@/components/shared/reveal";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { cn } from "@/lib/utils";

import type { App } from "../api/schemas";
import { APP_GROUPS } from "../lib/app-form";
import { letters, type BrandErrors } from "../lib/brand-form";

const ICONS: Record<(typeof APP_GROUPS)[number]["id"], LucideIcon> = { card: AppWindow, iphone: Smartphone, others: MonitorSmartphone, inside: LogIn };

type Props = { values: App; errors: BrandErrors; disabled: boolean; onChange: (next: App) => void; defaults?: App; canRestore?: boolean };

/**
 * The Home Screen app card: whether the store offers it, and the words of the card, its steps and the footer link. The
 * steps change only when a phone does, so their groups stay folded until opened, or until one has a problem to fix.
 */
export function AppFields({ values, errors, disabled, onChange, defaults, canRestore = false }: Props) {
  const base = useId();
  const [open, setOpen] = useState<readonly string[]>(["card"]);
  const set = (k: string, v: string) => onChange({ ...values, words: { ...values.words, [k]: v } });
  const r = restoreFor(defaults?.words, values.words, set, { canRestore, disabled, blankIsDefault: true });
  const a = aiFor("site.app", values.words, set, { canEdit: canRestore, disabled });
  return (
    <div className="grid gap-5">
      <div className="flex min-h-11 items-center gap-3 sm:min-h-9">
        <Switch id={`${base}-on`} data-site-field="app" checked={values.on} disabled={disabled} onCheckedChange={(on) => onChange({ ...values, on })} aria-label="Offer the Home Screen app on the store" />
        <label htmlFor={`${base}-on`} className="text-sm text-pretty text-foreground">
          <Reveal show={values.on}>Shown to shoppers, with a link in the footer</Reveal>
          <Reveal show={!values.on}>Hidden. Icons already added keep working.</Reveal>
        </label>
      </div>
      {canRestore ? null : <p className="text-sm text-muted-foreground">Only owners, admins and editors change this.</p>}
      <div role="alert" className="text-sm text-danger empty:hidden"><Reveal show={Boolean(errors.app)}>{errors.app}</Reveal></div>
      {APP_GROUPS.map((g) => {
        const wrong = g.words.some(({ key }) => errors[`app.${key}`]);
        const shown = wrong || open.includes(g.id);
        return (
          <div key={g.id} role="group" aria-labelledby={`${base}-${g.id}`} className="border-t border-border pt-2">
            <button
              type="button"
              id={`${base}-${g.id}`}
              aria-expanded={shown}
              aria-controls={`${base}-${g.id}-words`}
              onClick={() => setOpen((o) => (o.includes(g.id) ? o.filter((x) => x !== g.id) : [...o, g.id]))}
              className="flex min-h-11 w-full items-center gap-2 text-left text-[0.65rem] tracking-label text-muted-foreground uppercase outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            >
              {createElement(ICONS[g.id], { "aria-hidden": true, className: "size-3.5 shrink-0", strokeWidth: 1.5 })}
              <span className="mr-auto">{g.title}</span>
              <ChevronDown aria-hidden className={cn("size-4 shrink-0 transition-transform duration-200 motion-reduce:transition-none", shown && "rotate-180")} strokeWidth={1.5} />
            </button>
            <div id={`${base}-${g.id}-words`}>
              <Reveal show={shown} className="-mx-1 px-1">
                <div className="grid gap-5 pt-2 pb-1 sm:grid-cols-2">
                  {g.words.map(({ key, max, label, hint, ai }) => {
                    const id = `${base}-${key}`;
                    const err = errors[`app.${key}`];
                    const value = values.words[key] ?? "";
                    const sentence = max >= 60;
                    return (
                      <FormField key={key} id={id} className={sentence ? "col-span-full" : undefined} restore={r(key)} ai={ai ? a(key) : undefined} label={label} error={err} hint={<>{hint} {letters(value)} of {max}</>}>
                        {sentence ? (
                          // A sentence, so its box shows it in full, on a phone too; a typed line break becomes a space.
                          <Textarea {...fieldProps(id, err, true)} data-site-field={`app.${key}`} value={value} disabled={disabled} placeholder={defaults?.words[key]} rows={2} onChange={(e) => set(key, e.target.value.replace(/\s*\n\s*/g, " "))} className="min-h-16 text-base sm:text-sm" />
                        ) : (
                          <Input {...fieldProps(id, err, true)} data-site-field={`app.${key}`} value={value} disabled={disabled} placeholder={defaults?.words[key]} onChange={(e) => set(key, e.target.value)} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
                        )}
                      </FormField>
                    );
                  })}
                </div>
              </Reveal>
            </div>
          </div>
        );
      })}
      <p className="text-sm text-muted-foreground">Leave a box empty to use the words shown faintly inside it. The steps copy the names on the phone&apos;s own buttons, so change them only when a phone does.</p>
    </div>
  );
}

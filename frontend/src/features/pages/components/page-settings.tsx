"use client";

import { useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { LetterCount } from "@/components/shared/letter-count";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";

import type { PageErrors, PageValue } from "../lib/pages-form";
import { LIMITS } from "../lib/sections";

type Props = { page: PageValue; errors: PageErrors; disabled: boolean; onChange: (patch: Partial<PageValue>) => void };

const INPUT = "h-11 text-base sm:h-9 sm:text-sm";
const letters = (s: string) => [...s.trim()].length;

/** The title, web address, whether the page is on the store, and how it shows in search results. */
export function PageSettings({ page, errors, disabled, onChange }: Props) {
  const ids = { title: useId(), slug: useId(), on: useId(), seoTitle: useId(), seoDescription: useId() };
  return (
    <div className="grid gap-5">
      <div className="grid gap-5 sm:grid-cols-2">
        <FormField id={ids.title} label="Title" error={errors.title} hint={<LetterCount n={letters(page.title)} max={LIMITS.pageTitle} />}>
          <Input {...fieldProps(ids.title, errors.title, true)} value={page.title} disabled={disabled} onChange={(e) => onChange({ title: e.target.value })} autoComplete="off" className={INPUT} />
        </FormField>
        <FormField id={ids.slug} label="Web address" error={errors.slug} hint={`Shoppers see it as /pages/${page.slug.trim() || "web-address"}. Changing it breaks links to the old address.`}>
          <Input {...fieldProps(ids.slug, errors.slug, true)} value={page.slug} disabled={disabled} onChange={(e) => onChange({ slug: e.target.value.toLowerCase() })} autoComplete="off" autoCapitalize="none" spellCheck={false} className={INPUT} />
        </FormField>
      </div>
      <div className="flex items-center gap-2">
        <Switch id={ids.on} checked={!page.hidden} disabled={disabled} onCheckedChange={(on) => onChange({ hidden: !on })} />
        <label htmlFor={ids.on} className="min-w-0 text-sm text-pretty text-foreground">
          {page.hidden ? "Hidden. Shoppers get a page not found until you show it." : "Shown on the store once published."}
        </label>
      </div>
      <FormField id={ids.seoTitle} label="Search title" error={errors["seo.title"]} hint={<>The title in search results. Leave empty to use the page title. <LetterCount n={letters(page.seoTitle)} max={LIMITS.seoTitle} /></>}>
        <Input {...fieldProps(ids.seoTitle, errors["seo.title"], true)} value={page.seoTitle} disabled={disabled} onChange={(e) => onChange({ seoTitle: e.target.value })} autoComplete="off" className={INPUT} />
      </FormField>
      <FormField id={ids.seoDescription} label="Search description" error={errors["seo.description"]} hint={<>Shown under the title in search results. Plain words. <LetterCount n={letters(page.seoDescription)} max={LIMITS.seoDescription} /></>}>
        <Textarea {...fieldProps(ids.seoDescription, errors["seo.description"], true)} value={page.seoDescription} disabled={disabled} rows={3} onChange={(e) => onChange({ seoDescription: e.target.value.replace(/\s*\n\s*/g, " ") })} className="min-h-24 text-base sm:text-sm" />
      </FormField>
    </div>
  );
}

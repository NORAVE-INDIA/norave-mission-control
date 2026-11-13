"use client";

import { useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { LetterCount } from "@/components/shared/letter-count";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";

import { BRAND_MAX, PAGE_PLACEHOLDER, letters, type BrandErrors, type BrandValues } from "../lib/brand-form";

type Seo = BrandValues["seo"];
type Props = { values: Seo; errors: BrandErrors; disabled: boolean; onChange: (next: Seo) => void };

const INPUT = "h-11 text-base sm:h-9 sm:text-sm";

/** One result as a search engine lists it: the page title, then the description. */
function Result({ title, description }: { title: string; description: string }) {
  return (
    <div className="grid gap-0.5">
      <p className="truncate text-base leading-snug text-foreground">{title}</p>
      <p className="line-clamp-2 text-xs leading-relaxed text-pretty text-muted-foreground">{description || "No description yet. Search engines pick words from the page instead."}</p>
    </div>
  );
}

/** The store's title in search results, the pattern every page title follows, and the description. */
export function SeoFields({ values, errors, disabled, onChange }: Props) {
  const ids = { title: useId(), template: useId(), description: useId() };
  const title = values.title.trim() || "Store title";
  const template = values.template.trim();
  // A pattern the server would refuse gets no made up preview: the owner sees it needs fixing first.
  const validPattern = template.split(PAGE_PLACEHOLDER).length === 2 && template.split("%").length === 2;
  const product = validPattern ? template.replace(PAGE_PLACEHOLDER, "Classic Leather Belt") : null;
  return (
    <div className="@container">
      <div className="grid gap-5 @2xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <div className="grid content-start gap-5">
          <FormField id={ids.title} label="Store title" error={errors["seo.title"]} hint={<>The home page&apos;s title in search results and browser tabs. <LetterCount n={letters(values.title)} max={BRAND_MAX.seoTitle} /></>}>
            <Input {...fieldProps(ids.title, errors["seo.title"], true)} data-site-field="seoTitle" value={values.title} disabled={disabled} placeholder="NORAVE" onChange={(e) => onChange({ ...values, title: e.target.value })} autoComplete="off" className={INPUT} />
          </FormField>
          <FormField id={ids.template} label="Page title pattern" error={errors["seo.title_template"]} hint={<>%s is where each page&apos;s own name goes. <LetterCount n={letters(values.template)} max={BRAND_MAX.seoTemplate} /></>}>
            <Input {...fieldProps(ids.template, errors["seo.title_template"], true)} value={values.template} disabled={disabled} placeholder="%s | NORAVE" onChange={(e) => onChange({ ...values, template: e.target.value })} autoComplete="off" className={INPUT} />
          </FormField>
          <FormField id={ids.description} label="Description" error={errors["seo.description"]} hint={<>Shown under the title in search results and link previews. Plain words, no formatting. <LetterCount n={letters(values.description)} max={BRAND_MAX.seoDescription} /></>}>
            <Textarea {...fieldProps(ids.description, errors["seo.description"], true)} value={values.description} disabled={disabled} rows={3} placeholder="Cowboy hats, leather belts, boots and wallets, made with care." onChange={(e) => onChange({ ...values, description: e.target.value.replace(/\s*\n\s*/g, " ") })} className="min-h-24 text-base sm:text-sm" />
          </FormField>
        </div>
        <section aria-label="Search results preview" data-testid="seo-preview" className="grid content-start gap-4 border border-border bg-surface p-4">
          <p className="text-[0.6875rem] tracking-[0.18em] text-muted-foreground uppercase">As search results, not live</p>
          <Result title={title} description={values.description.trim()} />
          {product ? (
            <Result title={product} description={values.description.trim()} />
          ) : (
            <p className="text-sm text-pretty text-muted-foreground">Put %s once in the page title pattern to see how a product page shows.</p>
          )}
          <p className="text-xs text-pretty text-muted-foreground">A product or page with its own description shows that instead.</p>
        </section>
      </div>
    </div>
  );
}

"use client";

import { useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { aiFor } from "@/components/shared/ai-words";
import { restoreFor } from "@/components/shared/restore-default";
import { LetterCount } from "@/components/shared/letter-count";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { useSession } from "@/features/auth/components/session-provider";
import { env } from "@/lib/env";

import { BRAND_MAX, PAGE_PLACEHOLDER, letters, type BrandErrors, type BrandValues } from "../lib/brand-form";

type Seo = BrandValues["seo"];
type Props = { values: Seo; errors: BrandErrors; disabled: boolean; onChange: (next: Seo) => void; defaults?: { title: string; template: string; description: string }; canRestore?: boolean };

const INPUT = "h-11 text-base sm:h-9 sm:text-sm";

/** One result as a search engine lists it: the page title, then the description. */
export function Result({ title, description }: { title: string; description: string }) {
  return (
    <div className="grid gap-0.5">
      <p className="truncate text-base leading-snug text-foreground">{title}</p>
      <p className="line-clamp-2 text-xs leading-relaxed text-pretty text-muted-foreground">{description || "No description yet. Search engines pick words from the page instead."}</p>
    </div>
  );
}

/** The store's title in search results, the pattern every page title follows, and the description. */
export function SeoFields({ values, errors, disabled, onChange, defaults, canRestore = false }: Props) {
  const ids = { title: useId(), template: useId(), description: useId(), training: useId(), feed: useId() };
  const r = restoreFor(defaults, values, (k, v) => onChange({ ...values, [k]: v }), { canRestore, disabled });
  const a = aiFor("site", values, (k, v) => onChange({ ...values, [k]: v }), { canEdit: canRestore, disabled });
  const canAI = useSession().can("ai.manage");
  const title = values.title.trim() || "Store title";
  const template = values.template.trim();
  // A pattern the server would refuse gets no made up preview: the owner sees it needs fixing first.
  const validPattern = template.split(PAGE_PLACEHOLDER).length === 2 && template.split("%").length === 2;
  const product = validPattern ? template.replace(PAGE_PLACEHOLDER, "Classic Leather Belt") : null;
  return (
    <div className="@container">
      <div className="grid gap-5 @2xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <div className="grid content-start gap-5">
          <FormField id={ids.title} restore={r("title")} label="Store title" error={errors["seo.title"]} hint={<>The home page&apos;s title in search results and browser tabs. <LetterCount n={letters(values.title)} max={BRAND_MAX.seoTitle} /></>}>
            <Input {...fieldProps(ids.title, errors["seo.title"], true)} data-site-field="seoTitle" value={values.title} disabled={disabled} placeholder="NORAVÉ" onChange={(e) => onChange({ ...values, title: e.target.value })} autoComplete="off" className={INPUT} />
          </FormField>
          <FormField id={ids.template} restore={r("template")} label="Page title pattern" error={errors["seo.title_template"]} hint={<>%s is where each page&apos;s own name goes. <LetterCount n={letters(values.template)} max={BRAND_MAX.seoTemplate} /></>}>
            <Input {...fieldProps(ids.template, errors["seo.title_template"], true)} value={values.template} disabled={disabled} placeholder="%s | NORAVÉ" onChange={(e) => onChange({ ...values, template: e.target.value })} autoComplete="off" className={INPUT} />
          </FormField>
          <FormField id={ids.description} restore={r("description")} ai={a("description", "site.seo.description")} label="Description" error={errors["seo.description"]} hint={<>Shown under the title in search results and link previews. Plain words, no formatting. <LetterCount n={letters(values.description)} max={BRAND_MAX.seoDescription} /></>}>
            <Textarea {...fieldProps(ids.description, errors["seo.description"], true)} value={values.description} disabled={disabled} rows={3} placeholder="Cowboy hats, leather belts, boots and wallets, made with care." onChange={(e) => onChange({ ...values, description: e.target.value.replace(/\s*\n\s*/g, " ") })} className="min-h-24 text-base sm:text-sm" />
          </FormField>
          <div className="grid gap-1.5">
            <div className="flex items-center gap-3">
              <Switch
                id={ids.training}
                checked={!values.aiTrainingOff}
                disabled={disabled || !canAI}
                onCheckedChange={(on) => onChange({ ...values, aiTrainingOff: !on })}
                aria-describedby={`${ids.training}-note`}
              />
              <label htmlFor={ids.training} className="text-sm font-medium text-foreground">
                Let AI companies learn from the store
              </label>
            </div>
            <p id={`${ids.training}-note`} className="text-xs text-pretty text-muted-foreground">
              {canAI
                ? "On helps a new brand be known by AI assistants. Off keeps out the crawlers that collect pages to train them. Google, Bing, ChatGPT search and other answer engines can always read the store."
                : "Owners and admins change the AI and Google feed settings."}
              {errors["seo.ai_training_off"] ? <span className="block text-danger">{errors["seo.ai_training_off"]}</span> : null}
            </p>
          </div>
          <div className="grid gap-1.5">
            <div className="flex items-center gap-3">
              <Switch id={ids.feed} checked={!values.feedOff} disabled={disabled || !canAI} onCheckedChange={(on) => onChange({ ...values, feedOff: !on })} aria-describedby={`${ids.feed}-note`} />
              <label htmlFor={ids.feed} className="text-sm font-medium text-foreground">
                Share the products with Google Shopping
              </label>
            </div>
            <p id={`${ids.feed}-note`} className="text-xs text-pretty text-muted-foreground">
              {canAI ? (
                <>
                  Google Merchant Center reads this address once a day: <span className="break-all text-foreground">{`${env.NEXT_PUBLIC_STORE_URL.replace(/\/+$/, "")}/feeds/google.xml`}</span>. Off takes the list down.
                </>
              ) : (
                "Owners and admins change the AI and Google feed settings."
              )}
              {errors["seo.feed_off"] ? <span className="block text-danger">{errors["seo.feed_off"]}</span> : null}
            </p>
          </div>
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

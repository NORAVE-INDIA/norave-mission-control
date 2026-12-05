"use client";

import { useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { aiFor } from "@/components/shared/ai-words";
import { restoreFor } from "@/components/shared/restore-default";
import { LetterCount } from "@/components/shared/letter-count";
import { MarkdownEditor } from "@/components/shared/markdown-editor";
import { Input } from "@/components/ui/input";
import { checkMarkdown } from "@/lib/markdown";

import { LIMITS, type Errors, type HomeValues } from "../lib/home-form";
import { HeroField } from "./hero-field";

type Props = { values: HomeValues; errors: Errors; disabled: boolean; onChange: (patch: Partial<HomeValues>) => void; defaults?: { eyebrow: string; headline: string; body: string }; canRestore?: boolean };

/** Eyebrow, headline, body, button and the hero photograph. */
export function HomeFields({ values, errors, disabled, onChange, defaults, canRestore = false }: Props) {
  const ids = { eyebrow: useId(), headline: useId(), body: useId(), label: useId(), href: useId() };
  const r = restoreFor(defaults, values, (k, v) => onChange({ [k]: v }), { canRestore, disabled });
  const a = aiFor("site", values, (k, v) => onChange({ [k]: v }), { canEdit: canRestore, disabled });
  return (
    <div className="grid gap-5">
      <FormField id={ids.eyebrow} restore={r("eyebrow")} ai={a("eyebrow", "site.home.eyebrow")} label="Eyebrow" error={errors.eyebrow} hint={<LetterCount n={checkMarkdown(values.eyebrow, "line").visible} max={LIMITS.eyebrow} />}>
        <MarkdownEditor kind="line" name="eyebrow" field={fieldProps(ids.eyebrow, errors.eyebrow, true)} dataField="eyebrow" value={values.eyebrow} disabled={disabled} onChange={(eyebrow) => onChange({ eyebrow })} />
      </FormField>
      <FormField id={ids.headline} restore={r("headline")} ai={a("headline", "site.home.headline")} label="Headline" error={errors.headline} hint={<LetterCount n={checkMarkdown(values.headline, "line").visible} max={LIMITS.headline} />}>
        <MarkdownEditor kind="line" name="headline" field={fieldProps(ids.headline, errors.headline, true)} dataField="headline" value={values.headline} disabled={disabled} onChange={(headline) => onChange({ headline })} />
      </FormField>
      <FormField id={ids.body} restore={r("body")} ai={a("body", "site.home.body")} label="Body" error={errors.body} hint={<LetterCount n={checkMarkdown(values.body, "text").visible} max={LIMITS.body} />}>
        <MarkdownEditor kind="text" name="body" field={fieldProps(ids.body, errors.body, true)} dataField="body" value={values.body} disabled={disabled} rows={4} onChange={(body) => onChange({ body })} />
      </FormField>
      <div className="grid gap-4 sm:grid-cols-2">
        <FormField id={ids.label} label="Button text" error={errors.ctaLabel} hint={<LetterCount n={values.ctaLabel.length} max={LIMITS.ctaLabel} />}>
          <Input {...fieldProps(ids.label, errors.ctaLabel, true)} data-site-field="ctaLabel" value={values.ctaLabel} disabled={disabled} onChange={(e) => onChange({ ctaLabel: e.target.value })} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
        </FormField>
        <FormField id={ids.href} label="Button link" error={errors.ctaHref} hint="A path like /collections/hats, or an address starting with https://">
          <Input {...fieldProps(ids.href, errors.ctaHref, true)} data-site-field="ctaHref" value={values.ctaHref} disabled={disabled} onChange={(e) => onChange({ ctaHref: e.target.value })} autoComplete="off" inputMode="url" className="h-11 text-base sm:h-9 sm:text-sm" />
        </FormField>
      </div>
      <HeroField hero={values.hero} disabled={disabled} error={errors.hero} onChange={(hero) => onChange({ hero })} />
    </div>
  );
}

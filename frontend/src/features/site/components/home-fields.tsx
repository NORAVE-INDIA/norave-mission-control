"use client";

import { useId } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";

import { LIMITS, type Errors, type HomeValues } from "../lib/home-form";
import { HeroField } from "./hero-field";

type Props = { values: HomeValues; errors: Errors; disabled: boolean; onChange: (patch: Partial<HomeValues>) => void };

function Counter({ n, max }: { n: number; max: number }) {
  return <span className={n > max ? "text-danger tabular-nums" : "tabular-nums"}>{n} of {max}</span>;
}

/** Eyebrow, headline, body, button and the hero photograph. */
export function HomeFields({ values, errors, disabled, onChange }: Props) {
  const ids = { eyebrow: useId(), headline: useId(), body: useId(), label: useId(), href: useId() };
  return (
    <div className="grid gap-5">
      <FormField id={ids.eyebrow} label="Eyebrow" error={errors.eyebrow} hint={<Counter n={values.eyebrow.length} max={LIMITS.eyebrow} />}>
        <Input {...fieldProps(ids.eyebrow, errors.eyebrow, true)} data-site-field="eyebrow" value={values.eyebrow} disabled={disabled} onChange={(e) => onChange({ eyebrow: e.target.value })} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
      <FormField id={ids.headline} label="Headline" error={errors.headline} hint={<Counter n={values.headline.length} max={LIMITS.headline} />}>
        <Input {...fieldProps(ids.headline, errors.headline, true)} data-site-field="headline" value={values.headline} disabled={disabled} onChange={(e) => onChange({ headline: e.target.value })} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
      <FormField id={ids.body} label="Body" error={errors.body} hint={<Counter n={values.body.length} max={LIMITS.body} />}>
        <Textarea {...fieldProps(ids.body, errors.body, true)} data-site-field="body" value={values.body} disabled={disabled} rows={4} onChange={(e) => onChange({ body: e.target.value })} className="text-base sm:text-sm" />
      </FormField>
      <div className="grid gap-4 sm:grid-cols-2">
        <FormField id={ids.label} label="Button text" error={errors.ctaLabel} hint={<Counter n={values.ctaLabel.length} max={LIMITS.ctaLabel} />}>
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

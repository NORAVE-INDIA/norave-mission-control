"use client";

import { RotateCcw } from "lucide-react";
import { useId } from "react";

import { Button } from "@/components/ui/button";

import type { BrandErrors, BrandValues } from "../lib/brand-form";
import { BODY_FONTS, DEFAULT_FONTS, HEADING_FONTS, type FontOption } from "../lib/fonts";

type Fonts = BrandValues["fonts"];
type Props = { values: Fonts; errors: BrandErrors; disabled: boolean; onChange: (next: Fonts) => void };

type ChoiceProps = {
  legend: string;
  hint: string;
  options: FontOption[];
  value: string;
  error?: string;
  disabled: boolean;
  sample: (f: FontOption) => React.ReactNode;
  onPick: (key: string) => void;
};

/** One row of font cards: each card shows its font drawing real store words and a price, so the pick is made by eye. */
function FontChoice({ legend, hint, options, value, error, disabled, sample, onPick }: ChoiceProps) {
  const name = useId();
  const hintId = `${name}-hint`;
  const errorId = `${name}-error`;
  return (
    <fieldset aria-describedby={error ? `${hintId} ${errorId}` : hintId} className="@container grid gap-3">
      {/* A legend sits outside the grid, so the hint gets its own top space instead of a negative margin. */}
      <legend className="mb-1 text-sm font-medium text-foreground">{legend}</legend>
      <p id={hintId} className="text-xs text-pretty text-muted-foreground">{hint}</p>
      <div className="grid gap-2 @md:grid-cols-2">
        {options.map((f) => (
          <label
            key={f.key}
            className="group grid cursor-pointer content-start gap-2 border border-border p-3 transition-colors hover:border-border-strong has-[input:checked]:border-foreground has-[input:disabled]:cursor-not-allowed has-[input:disabled]:opacity-60 has-[input:focus-visible]:ring-2 has-[input:focus-visible]:ring-ring"
          >
            <input type="radio" name={name} value={f.key} checked={value === f.key} disabled={disabled} onChange={() => onPick(f.key)} className="sr-only" />
            <span className="flex items-center justify-between gap-3 text-sm text-foreground">
              {f.name}
              <span aria-hidden className="grid size-4 shrink-0 place-items-center rounded-full border border-border-strong group-has-[input:checked]:border-foreground">
                <span className="size-2 rounded-full bg-foreground opacity-0 group-has-[input:checked]:opacity-100" />
              </span>
            </span>
            {sample(f)}
            {f.note ? <span className="text-xs text-pretty text-muted-foreground">{f.note}</span> : null}
          </label>
        ))}
      </div>
      {error ? <p id={errorId} className="text-sm text-danger">{error}</p> : null}
    </fieldset>
  );
}

const headingSample = (f: FontOption) => (
  <span aria-hidden className="grid gap-1 text-foreground">
    <span className="text-2xl leading-tight text-balance" style={{ fontFamily: f.headline }}>The House of Western Couture</span>
    <span className="text-lg leading-tight" style={{ fontFamily: f.display }}>Ranch Felt Cowboy Hat ₹1,499</span>
  </span>
);

const bodySample = (f: FontOption) => (
  <span aria-hidden className="text-sm leading-relaxed text-pretty text-foreground" style={{ fontFamily: f.display }}>
    Hats, belts, boots and wallets. Made with care, built to last. From ₹1,499.
  </span>
);

/** The store's heading font and body font, picked from the bundled set, with a way back to the house fonts. */
export function FontFields({ values, errors, disabled, onChange }: Props) {
  const isDefault = values.heading === DEFAULT_FONTS.heading && values.body === DEFAULT_FONTS.body;
  return (
    <div className="grid gap-6">
      <FontChoice
        legend="Headings"
        hint="Headlines and headings on every store page. The wordmark keeps its own font."
        options={HEADING_FONTS}
        value={values.heading}
        error={errors["fonts.heading"]}
        disabled={disabled}
        sample={headingSample}
        onPick={(heading) => onChange({ ...values, heading })}
      />
      <FontChoice
        legend="Body text"
        hint="Descriptions, menus, prices and buttons."
        options={BODY_FONTS}
        value={values.body}
        error={errors["fonts.body"]}
        disabled={disabled}
        sample={bodySample}
        onPick={(body) => onChange({ ...values, body })}
      />
      <Button type="button" variant="outline" className="h-11 justify-self-start px-3 sm:h-9" disabled={disabled || isDefault} onClick={() => onChange({ ...DEFAULT_FONTS })}>
        <RotateCcw aria-hidden strokeWidth={1.5} />
        Reset to default
      </Button>
    </div>
  );
}

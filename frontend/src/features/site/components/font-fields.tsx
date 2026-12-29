"use client";

import { RotateCcw } from "lucide-react";

import { Button } from "@/components/ui/button";

import type { BrandErrors, BrandValues } from "../lib/brand-form";
import { BODY_FONTS, DEFAULT_FONTS, HEADING_FONTS, type FontOption } from "../lib/fonts";
import { ChoiceCards } from "./choice-cards";

type Fonts = BrandValues["fonts"];
type Props = { values: Fonts; errors: BrandErrors; disabled: boolean; onChange: (next: Fonts) => void };

const headingSample = (f: FontOption) => (
  <span aria-hidden className="grid gap-1 text-foreground">
    <span className="text-2xl leading-tight text-balance" style={{ fontFamily: f.headline }}>The House of Western Couture</span>
    <span className="text-lg leading-tight" style={{ fontFamily: f.display }}>Ranch Felt Cowboy Hat ₹1,499</span>
  </span>
);

const bodySample = (f: FontOption) => (
  <span aria-hidden className="text-sm leading-relaxed text-pretty text-foreground" style={{ fontFamily: f.display }}>
    Luxurious leather and accessories. Made with care, built to last. From ₹1,499.
  </span>
);

/** The store's heading font and body font, picked from the bundled set, with a way back to the house fonts. */
export function FontFields({ values, errors, disabled, onChange }: Props) {
  const isDefault = values.heading === DEFAULT_FONTS.heading && values.body === DEFAULT_FONTS.body;
  return (
    <div className="grid gap-6">
      <ChoiceCards
        legend="Headings"
        hint="Headlines and headings on every store page. The wordmark keeps its own font."
        options={HEADING_FONTS}
        value={values.heading}
        error={errors["fonts.heading"]}
        disabled={disabled}
        sample={headingSample}
        onPick={(heading) => onChange({ ...values, heading })}
      />
      <ChoiceCards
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

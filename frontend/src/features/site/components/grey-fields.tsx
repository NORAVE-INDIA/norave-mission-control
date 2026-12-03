"use client";

import { RotateCcw } from "lucide-react";

import { Button } from "@/components/ui/button";

import type { BrandErrors, BrandValues } from "../lib/brand-form";
import { DEFAULT_GREYS, GREY_SETS, type GreyOption, type GreySteps } from "../lib/greys";
import { ChoiceCards } from "./choice-cards";

type Theme = BrandValues["theme"];
type Props = { values: Theme; errors: BrandErrors; disabled: boolean; onChange: (next: Theme) => void };

/** A small store panel drawn in one theme's greys: a quiet surface with its border, a line of grey text and a price. */
function Swatch({ steps, page, ink }: { steps: GreySteps; page: string; ink: string }) {
  return (
    <span className="grid gap-1.5 p-2" style={{ backgroundColor: page }}>
      <span className="grid gap-1 border p-2" style={{ backgroundColor: steps.surface, borderColor: steps.border }}>
        <span className="text-sm" style={{ color: ink }}>₹1,499</span>
        <span className="text-xs" style={{ color: steps.muted }}>Complimentary delivery</span>
      </span>
      <span className="flex gap-1">
        {[steps.surfaceStrong, steps.borderStrong, steps.brandGrey].map((c) => (
          <span key={c} className="h-1.5 flex-1" style={{ backgroundColor: c }} />
        ))}
      </span>
    </span>
  );
}

const greySample = (g: GreyOption) => (
  <span aria-hidden className="grid grid-cols-2 border border-border">
    <Swatch steps={g.light} page="#ffffff" ink="#111111" />
    <Swatch steps={g.dark} page="#0a0a0a" ink="#f2f2f2" />
  </span>
);

/** The store's greys, picked from a fixed set inside the black and white look, with a way back to today's. */
export function GreyFields({ values, errors, disabled, onChange }: Props) {
  return (
    <div className="grid gap-6">
      <ChoiceCards
        legend="Greys"
        hint="Panels, lines and small grey text on every store page, in light and dark. Black and white stay as they are."
        options={GREY_SETS}
        value={values.greys}
        error={errors["theme.greys"]}
        disabled={disabled}
        sample={greySample}
        onPick={(greys) => onChange({ greys })}
      />
      <Button type="button" variant="outline" className="h-11 justify-self-start px-3 sm:h-9" disabled={disabled || values.greys === DEFAULT_GREYS} onClick={() => onChange({ greys: DEFAULT_GREYS })}>
        <RotateCcw aria-hidden strokeWidth={1.5} />
        Reset to default
      </Button>
    </div>
  );
}

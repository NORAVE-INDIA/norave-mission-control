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

/** The new store's highlight (Phase 19b), as its store palette paints it: the fill and its words, light and dark. */
type AccentOption = { key: "red" | "ink"; name: string; note: string; light: [string, string]; dark: [string, string] };
const ACCENTS: AccentOption[] = [
  { key: "red", name: "Red", note: "The new store's lit dock button, bag count and chosen size in a deep red.", light: ["#b3261e", "#ffffff"], dark: ["#c62828", "#ffffff"] },
  { key: "ink", name: "Ink", note: "The same places in black, and in cream on dark.", light: ["#151412", "#f4f3f0"], dark: ["#f0ebe1", "#0c0c0c"] },
];

const accentSample = (o: AccentOption) => (
  <span aria-hidden className="grid grid-cols-2 border border-border">
    {([[o.light, "#f4f3f0"], [o.dark, "#0c0c0c"]] as const).map(([[fill, ink], page]) => (
      <span key={page} className="grid place-items-center p-3" style={{ backgroundColor: page }}>
        <span className="rounded-full px-3 py-1 text-xs" style={{ backgroundColor: fill, color: ink }}>Add to bag</span>
      </span>
    ))}
  </span>
);

const greySample = (g: GreyOption) => (
  <span aria-hidden className="grid grid-cols-2 border border-border">
    <Swatch steps={g.light} page="#ffffff" ink="#111111" />
    <Swatch steps={g.dark} page="#0a0a0a" ink="#f2f2f2" />
  </span>
);

/** The store's greys, picked from a fixed set inside the black and white look, and the new store's highlight, with a
 * way back to the defaults. */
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
        onPick={(greys) => onChange({ ...values, greys })}
      />
      <ChoiceCards
        legend="Highlight in the new store"
        hint="Today's store stays black and white. Sale prices stay red either way."
        options={ACCENTS}
        value={values.accent}
        error={errors["theme.accent"]}
        disabled={disabled}
        sample={accentSample}
        onPick={(accent) => onChange({ ...values, accent: accent === "ink" ? "ink" : "red" })}
      />
      <Button type="button" variant="outline" className="h-11 justify-self-start px-3 sm:h-9" disabled={disabled || (values.greys === DEFAULT_GREYS && values.accent === "red")} onClick={() => onChange({ greys: DEFAULT_GREYS, accent: "red" })}>
        <RotateCcw aria-hidden strokeWidth={1.5} />
        Reset to default
      </Button>
    </div>
  );
}

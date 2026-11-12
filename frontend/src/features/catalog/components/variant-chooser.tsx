"use client";

import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";

import type { Variant } from "../api/schemas";
import { variantName } from "./variant-row";

type Props = { variants: readonly Variant[]; selected: readonly string[]; onChange: (ids: string[]) => void; error?: string };

/** "All variants" and one box per variant, for dialogs that change several at once. */
export function VariantChooser({ variants, selected, onChange, error }: Props) {
  const all = variants.length > 0 && variants.every((v) => selected.includes(v.id));
  return (
    <fieldset className="m-0 grid min-w-0 gap-1 border-0 p-0">
      <legend className="mb-1 text-sm font-medium text-foreground">Apply to</legend>
      <div className="flex min-h-11 items-center gap-2 sm:min-h-9">
        <Checkbox id="vc-all" checked={all} onCheckedChange={(c) => onChange(c === true ? variants.map((v) => v.id) : [])} />
        <Label htmlFor="vc-all">All variants ({variants.length})</Label>
      </div>
      <ul className="max-h-40 overflow-y-auto border-l border-border pl-3">
        {variants.map((v) => (
          <li key={v.id} className="flex min-h-11 items-center gap-2 sm:min-h-9">
            <Checkbox id={`vc-${v.id}`} checked={selected.includes(v.id)} onCheckedChange={(c) => onChange(c === true ? [...selected, v.id] : selected.filter((x) => x !== v.id))} />
            <Label htmlFor={`vc-${v.id}`} className="min-w-0 flex-wrap gap-x-2">
              {variantName(v)}
              <span className="font-mono text-xs font-normal text-muted-foreground">{v.sku}</span>
            </Label>
          </li>
        ))}
      </ul>
      {error ? (
        <p role="alert" className="text-xs text-danger">
          {error}
        </p>
      ) : null}
    </fieldset>
  );
}

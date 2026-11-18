"use client";

import { useId } from "react";

import { Switch } from "@/components/ui/switch";

import { partnersState, setPartnersShown, type SectionValue } from "../lib/pages-form";

type Props = { sections: readonly SectionValue[]; disabled: boolean; onChange: (sections: SectionValue[]) => void };

const LINE = {
  shown: "Every partner profile shows on the store once you publish.",
  hidden: "The partner profiles are kept here but left off the store.",
  mixed: "Some partner profiles are hidden. Switch on to show them all.",
} as const;

/** One switch that shows or hides every partner profile on the page at once. Nothing shows on a page without them. */
export function PartnersSwitch({ sections, disabled, onChange }: Props) {
  const id = useId();
  const state = partnersState(sections);
  if (state === "none") return null;
  return (
    <div className="flex min-h-11 items-start gap-3 border border-border bg-surface px-4 py-3 sm:min-h-9">
      <Switch id={id} className="mt-0.5" checked={state === "shown"} disabled={disabled} onCheckedChange={(on) => onChange(setPartnersShown(sections, on))} />
      <label htmlFor={id} className="grid gap-0.5 text-sm text-pretty">
        <span className="text-foreground">Show the partners</span>
        <span className="text-muted-foreground">{LINE[state]}</span>
      </label>
    </div>
  );
}

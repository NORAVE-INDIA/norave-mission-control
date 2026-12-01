"use client";

import { useId, useState } from "react";

import { DateField } from "@/components/shared/date-field";
import { PxSelect } from "@/components/shared/px-select";

import { presetOf, presetRange, RANGE_PRESETS, type Range } from "../lib/visits";

type Props = { value: Range; onChange: (next: Range) => void };

/** Picks the days to look at: a quick choice, or two dates. Days are in IST. */
export function DateRangeField({ value, onChange }: Props) {
  const [picking, setPicking] = useState(false);
  const preset = picking ? "custom" : presetOf(value);
  const fromId = useId();
  const toId = useId();
  return (
    <div className="flex flex-wrap items-end gap-3">
      <div className="grid gap-1.5">
        <span className="tracking-label text-[0.65rem] uppercase text-muted-foreground">Days</span>
        <PxSelect
          label="Days to look at"
          value={preset}
          items={RANGE_PRESETS}
          onChange={(v) => {
            const r = presetRange(v);
            setPicking(r === null);
            if (r) onChange(r);
          }}
          className="h-11 min-w-40 sm:h-9"
        />
      </div>
      {preset === "custom" ? (
        <>
          <div className="grid gap-1.5">
            <label htmlFor={fromId} className="tracking-label text-[0.65rem] uppercase text-muted-foreground">From</label>
            <DateField id={fromId} label="From" value={value.from} max={value.to} onChange={(v) => v && onChange({ from: v, to: value.to })} className="w-40" />
          </div>
          <div className="grid gap-1.5">
            <label htmlFor={toId} className="tracking-label text-[0.65rem] uppercase text-muted-foreground">To</label>
            <DateField id={toId} label="To" value={value.to} min={value.from} onChange={(v) => v && onChange({ from: value.from, to: v })} className="w-40" />
          </div>
        </>
      ) : null}
    </div>
  );
}

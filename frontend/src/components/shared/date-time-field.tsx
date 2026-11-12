"use client";

import { useId, useState } from "react";

import { Input } from "@/components/ui/input";
import { DEFAULT_PARTS, isoFromParts, partsFromIso, todayLocal, type DateTimeParts, type Meridiem } from "@/lib/datetime-parts";

import { OptionSelect } from "./option-select";

const HOURS = Array.from({ length: 12 }, (_, i) => ({ value: String(i + 1), label: String(i + 1) }));
const MERIDIEMS = [
  { value: "AM", label: "AM" },
  { value: "PM", label: "PM" },
];

function minuteItems(current: number) {
  const steps = new Set([0, 5, 10, 15, 20, 25, 30, 35, 40, 45, 50, 55, current]);
  return [...steps].sort((a, b) => a - b).map((m) => ({ value: String(m), label: String(m).padStart(2, "0") }));
}

type Props = {
  id?: string;
  /** A timestamp, or "" for none. */
  value: string;
  onChange: (iso: string) => void;
  /** Earliest day offered. Defaults to today. */
  min?: string;
  disabled?: boolean;
  describedBy?: string;
  invalid?: boolean;
  /** Names the group, for example "Starts". */
  label: string;
};

/** A date and a 12 hour time (hour, minute, AM or PM) with no native time box. Gives back a timestamp. */
export function DateTimeField({ id, value, onChange, min, disabled, describedBy, invalid, label }: Props) {
  const own = useId();
  const base = id ?? own;
  const [parts, setParts] = useState<DateTimeParts>(() => (value ? partsFromIso(value) : DEFAULT_PARTS));
  const [seen, setSeen] = useState(value);
  // Changed from outside (reset): show it. Our own picks give the same text back, so they never land here.
  if (seen !== value) {
    setSeen(value);
    if (value !== isoFromParts(parts)) setParts(value ? partsFromIso(value) : DEFAULT_PARTS);
  }

  const set = (patch: Partial<DateTimeParts>) => {
    const next = { ...parts, ...patch };
    setParts(next);
    onChange(isoFromParts(next));
  };

  return (
    <div role="group" aria-label={label} className="grid grid-cols-3 gap-2 sm:grid-cols-[minmax(9rem,1fr)_4rem_4rem_4.5rem]">
      <Input id={base} type="date" aria-label={`${label} date`} aria-invalid={invalid || undefined} aria-describedby={describedBy} value={parts.date} min={min ?? todayLocal()} disabled={disabled} onChange={(e) => set({ date: e.target.value })} className="col-span-3 h-11 text-base sm:col-span-1 sm:h-9 sm:text-sm" />
      <OptionSelect label={`${label} hour`} value={String(parts.hour)} items={HOURS} disabled={disabled} onChange={(v) => set({ hour: Number(v) })} />
      <OptionSelect label={`${label} minute`} value={String(parts.minute)} items={minuteItems(parts.minute)} disabled={disabled} onChange={(v) => set({ minute: Number(v) })} />
      <OptionSelect label={`${label} AM or PM`} value={parts.meridiem} items={MERIDIEMS} disabled={disabled} onChange={(v) => set({ meridiem: v as Meridiem })} />
    </div>
  );
}

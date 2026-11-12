"use client";

import { OptionSelect } from "@/components/shared/option-select";

const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
const MONTH_ITEMS = [{ value: "", label: "Month" }, ...MONTHS.map((m, i) => ({ value: String(i + 1).padStart(2, "0"), label: m }))];

type Props = { id?: string; /** 2026-03, or "" for none. */ value: string; onChange: (value: string) => void; label: string; disabled?: boolean; invalid?: boolean; describedBy?: string };

/** Month and year pickers (no native date box). Gives back 2026-03, or "" until both are chosen. */
export function MonthYearField({ id, value, onChange, label, disabled, invalid, describedBy }: Props) {
  const [year = "", month = ""] = value.split("-");
  const now = new Date().getFullYear();
  const years = [{ value: "", label: "Year" }, ...Array.from({ length: now + 1 - 2000 + 1 }, (_, i) => String(now + 1 - i)).map((y) => ({ value: y, label: y }))];
  const set = (y: string, m: string) => onChange(y && m ? `${y}-${m}` : "");
  return (
    <div role="group" aria-label={label} className="grid grid-cols-2 gap-2">
      <OptionSelect id={id} label={`${label} month`} value={month} items={MONTH_ITEMS} disabled={disabled} invalid={invalid} describedBy={describedBy} onChange={(m) => set(year || String(now), m)} />
      <OptionSelect label={`${label} year`} value={year} items={years} disabled={disabled} invalid={invalid} describedBy={describedBy} onChange={(y) => set(y, month || "01")} />
    </div>
  );
}

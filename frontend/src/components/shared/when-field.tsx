"use client";

import { DateTimeField } from "@/components/shared/date-time-field";
import { Switch } from "@/components/ui/switch";

/** An optional moment: a switch, and the date and time once it is on (redeem codes, share links). */
export function WhenField({ label, value, onChange, error }: { label: string; value: string | null; onChange: (v: string | null) => void; error?: string }) {
  return (
    <div className="grid gap-2">
      <label className="flex min-h-11 items-center justify-between gap-3 text-sm">
        {label}
        <Switch checked={value !== null} onCheckedChange={(on) => onChange(on ? new Date(Date.now() + 3600_000).toISOString() : null)} />
      </label>
      {value !== null ? <DateTimeField label={label} value={value} onChange={onChange} invalid={Boolean(error)} /> : null}
      {error ? <p role="alert" className="text-xs text-danger">{error}</p> : null}
    </div>
  );
}

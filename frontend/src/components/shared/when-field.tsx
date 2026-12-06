"use client";

import { DateTimeField } from "@/components/shared/date-time-field";
import { Switch } from "@/components/ui/switch";

/** An optional moment: a switch, and the date and time once it is on (redeem codes, share links). */
export function WhenField({ label, value, onChange, error, disabled }: { label: string; value: string | null; onChange: (v: string | null) => void; error?: string; disabled?: boolean }) {
  return (
    <div className="grid gap-2">
      <label className="flex min-h-11 items-center justify-between gap-3 text-sm">
        {label}
        <Switch checked={value !== null} disabled={disabled} onCheckedChange={(on) => onChange(on ? new Date(Date.now() + 3600_000).toISOString() : null)} />
      </label>
      {value !== null ? <DateTimeField label={label} value={value} onChange={onChange} invalid={Boolean(error)} disabled={disabled} /> : null}
      {error ? <p role="alert" className="text-xs text-danger">{error}</p> : null}
    </div>
  );
}

"use client";

import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { cn } from "@/lib/utils";

export type Option = { value: string; label: string };

/** An empty value ("") cannot be picked in the underlying list, so it travels under this key. */
const EMPTY_KEY = "__empty";

type OptionSelectProps = {
  id?: string;
  value: string;
  onChange: (value: string) => void;
  /** Include { value: "", label: "Not set" } to let the person clear the choice. */
  items: readonly Option[];
  placeholder?: string;
  disabled?: boolean;
  invalid?: boolean;
  describedBy?: string;
  /** Names the control when there is no visible label tied to `id`. */
  label?: string;
  className?: string;
};

/** The one dropdown for "pick one of these". Large on phones, never a native select. */
export function OptionSelect({ id, value, onChange, items, placeholder, disabled, invalid, describedBy, label, className }: OptionSelectProps) {
  const keyed = items.map((i) => ({ value: i.value === "" ? EMPTY_KEY : i.value, label: i.label }));
  return (
    <Select
      value={value === "" && !items.some((i) => i.value === "") ? null : value === "" ? EMPTY_KEY : value}
      items={keyed}
      disabled={disabled}
      onValueChange={(v) => {
        if (v) onChange(v === EMPTY_KEY ? "" : v);
      }}
    >
      <SelectTrigger id={id} aria-label={label} aria-invalid={invalid || undefined} aria-describedby={describedBy} className={cn("h-11 w-full text-base sm:h-9 sm:text-sm", className)}>
        <SelectValue placeholder={placeholder} />
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={false} className="min-w-40">
        {keyed.map((i) => (
          <SelectItem key={i.value} value={i.value} className="min-h-10 sm:min-h-8">
            {i.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

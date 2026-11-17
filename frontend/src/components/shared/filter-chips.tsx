"use client";

import { cn } from "@/lib/utils";

type Option = { value: string; label: string };

type FilterChipsProps = {
  /** Names the group for screen readers, for example "Where they came from". */
  label: string;
  options: readonly Option[];
  /** The chosen value, or "" for all. */
  value: string;
  onChange: (value: string) => void;
  /** The text of the chip that clears the choice. */
  allLabel?: string;
  className?: string;
};

/** A row of small chips where one is on at a time. Picking the chosen one again clears it. */
export function FilterChips({ label, options, value, onChange, allLabel = "All", className }: FilterChipsProps) {
  const all: Option[] = [{ value: "", label: allLabel }, ...options];
  return (
    <div role="group" aria-label={label} className={cn("flex flex-wrap gap-1.5", className)}>
      {all.map((o) => {
        const on = o.value === value;
        return (
          <button
            key={o.value || "all"}
            type="button"
            aria-pressed={on}
            onClick={() => onChange(on ? "" : o.value)}
            className={cn(
              "inline-flex h-11 items-center border px-3 text-xs transition-colors duration-150 sm:h-8",
              on ? "border-foreground bg-foreground text-background" : "border-border text-muted-foreground hover:border-foreground hover:text-foreground",
            )}
          >
            {o.label}
          </button>
        );
      })}
    </div>
  );
}

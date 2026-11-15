"use client";

import { cn } from "@/lib/utils";

type Option = { value: string; label: string };

type PillGroupProps = {
  /** Names the group for screen readers, for example "Rank by". */
  label: string;
  options: readonly Option[];
  value: string;
  onChange: (value: string) => void;
  className?: string;
};

/** A row of small pill buttons where one is always on. Unlike FilterChips, picking the chosen one does nothing. */
export function PillGroup({ label, options, value, onChange, className }: PillGroupProps) {
  return (
    <div role="group" aria-label={label} className={cn("flex flex-wrap gap-1.5", className)}>
      {options.map((o) => {
        const on = o.value === value;
        return (
          <button
            key={o.value}
            type="button"
            aria-pressed={on}
            onClick={() => !on && onChange(o.value)}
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

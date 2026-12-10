"use client";

import type { LucideIcon } from "lucide-react";

import { cn } from "@/lib/utils";

type Option = { value: string; label: string; icon?: LucideIcon; count?: number };

type PillGroupProps = {
  /** Names the group for screen readers, for example "Rank by". */
  label: string;
  options: readonly Option[];
  value: string;
  onChange: (value: string) => void;
  className?: string;
};

/** A row of small pill buttons where one is always on. Unlike FilterChips, picking the chosen one does nothing. A
 * count, when given, sits after the label in quieter type. */
export function PillGroup({ label, options, value, onChange, className }: PillGroupProps) {
  return (
    <div role="group" aria-label={label} className={cn("flex flex-wrap gap-1.5", className)}>
      {options.map((o) => {
        const on = o.value === value;
        const Icon = o.icon;
        return (
          <button
            key={o.value}
            type="button"
            aria-pressed={on}
            onClick={() => !on && onChange(o.value)}
            className={cn(
              "inline-flex h-11 items-center gap-1.5 border px-3 text-xs transition-colors duration-150 sm:h-8",
              on ? "border-foreground bg-foreground text-background" : "border-border text-muted-foreground hover:border-foreground hover:text-foreground",
            )}
          >
            {Icon ? <Icon aria-hidden className="size-3.5 shrink-0" strokeWidth={1.5} /> : null}
            {o.label}
            {o.count ? (
              <span className="text-[0.7rem] tabular-nums opacity-60">
                <span className="sr-only">, </span>
                {o.count.toLocaleString("en-IN")}
              </span>
            ) : null}
          </button>
        );
      })}
    </div>
  );
}

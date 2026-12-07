"use client";

import { useEffect, useState } from "react";

import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

export type BarListItem = { key: string; label: string; value: number; valueText: string; hint?: string };

type Props = {
  /** What the bars are, for screen readers. */
  label: string;
  items: BarListItem[];
  /** The bar chosen now; the others fade. */
  selected?: string;
  /** Tapping a bar opens what it counts. */
  onSelect: (key: string) => void;
  className?: string;
};

/**
 * Horizontal bars where each bar is a button (Bklit's bar chart has no way to open what a bar counts). Long names fit on
 * a phone because the name sits above its bar. The bars grow once when shown, not with reduced motion.
 */
export function BarList({ label, items, selected, onSelect, className }: Props) {
  const top = Math.max(1, ...items.map((i) => i.value));
  const [grown, setGrown] = useState(false);
  useEffect(() => {
    const f = requestAnimationFrame(() => setGrown(true));
    return () => cancelAnimationFrame(f);
  }, []);
  return (
    <ul aria-label={label} className={cn("grid gap-x-8 gap-y-1 md:grid-cols-2", className)}>
      {items.map((it) => {
        const on = selected === it.key;
        return (
          <li key={it.key}>
            <button
              type="button"
              aria-pressed={on}
              onClick={() => onSelect(it.key)}
              className={cn(
                "grid min-h-11 w-full gap-1.5 py-1.5 text-left text-sm outline-none transition-opacity duration-150 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-4 focus-visible:ring-offset-background",
                selected && !on && "opacity-45",
              )}
            >
              <span className="flex items-baseline justify-between gap-3">
                {/* The visible words are the button's name (said with commas), so voice control can say what it sees (14e). */}
                <span className="min-w-0 truncate">{it.label}</span>
                <span className="shrink-0 tabular-nums">
                  <span className="sr-only">,</span>{" "}
                  {it.valueText}
                  {it.hint ? (
                    <span className="ml-2 text-xs text-muted-foreground">
                      <span className="sr-only">,</span>{" "}
                      {it.hint}
                    </span>
                  ) : null}
                </span>
              </span>
              <span className="block h-1.5 w-full bg-muted" aria-hidden>
                <span
                  className="block h-full origin-left bg-chart-1 transition-transform duration-500 ease-[cubic-bezier(0.23,1,0.32,1)] motion-reduce:transition-none"
                  // The bar's length is the data itself.
                  style={{ transform: `scaleX(${grown ? it.value / top : 0})` }}
                />
              </span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}

/** The bars while they load, in the same shape. */
export function BarListSkeleton({ rows = 4, className }: { rows?: number; className?: string }) {
  return (
    <ul aria-hidden className={cn("grid gap-x-8 gap-y-1 md:grid-cols-2", className)}>
      {Array.from({ length: rows }, (_, i) => (
        <li key={i} className="grid min-h-11 gap-1.5 py-1.5">
          <Skeleton className={cn("h-4", skeletonWidth(i))} />
          <Skeleton className="h-1.5 w-full" />
        </li>
      ))}
    </ul>
  );
}

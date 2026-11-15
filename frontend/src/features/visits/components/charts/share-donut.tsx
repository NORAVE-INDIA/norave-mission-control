"use client";

import { useMemo, useState } from "react";

import { PieCenter } from "@/components/charts/pie-center";
import { PieChart } from "@/components/charts/pie-chart";
import { PieSlice } from "@/components/charts/pie-slice";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

import { percentOf, SHARE_COLORS, SHARE_SWATCHES, topShares, type Share } from "../../lib/charts";

type ShareDonutProps = {
  /** Every group with its count; the biggest four are drawn and the rest folded together. */
  rows: Share[] | undefined;
  /** What the centre says when nothing is hovered, for example "Visits". */
  total: string;
  /** Read aloud in place of the drawing, for example "Visits by source". */
  label: string;
  /** Said when every group is zero. */
  empty: string;
  className?: string;
};

/** A donut of how a total splits (by source, by device), with a legend that names each slice, its count and share. */
export function ShareDonut({ rows, total, label, empty, className }: ShareDonutProps) {
  const [hovered, setHovered] = useState<number | null>(null);
  const shares = useMemo(() => topShares(rows ?? []), [rows]);
  const sum = shares.reduce((n, s) => n + s.value, 0);
  const data = useMemo(() => shares.map((s, i) => ({ label: s.label, value: s.value, color: SHARE_COLORS[i % SHARE_COLORS.length] })), [shares]);

  if (!rows) return <ShareDonutSkeleton className={className} />;
  if (sum === 0) return <p className={cn("py-6 text-sm text-muted-foreground", className)}>{empty}</p>;

  return (
    <figure aria-label={label} className={cn("m-0 grid items-center gap-5 sm:grid-cols-[minmax(0,11rem)_1fr]", className)}>
      <div className="mx-auto aspect-square w-40 sm:w-full">
        <PieChart data={data} innerRadius={56} padAngle={0.02} cornerRadius={2} hoveredIndex={hovered} onHoverChange={setHovered}>
          {data.map((d, i) => (
            <PieSlice key={d.label} index={i} />
          ))}
          <PieCenter defaultLabel={total} valueClassName="font-display text-foreground" labelClassName="text-muted-foreground" />
        </PieChart>
      </div>
      <figcaption>
        <ul className="grid gap-1">
          {shares.map((s, i) => (
            <li key={s.key}>
              <button
                type="button"
                onMouseEnter={() => setHovered(i)}
                onMouseLeave={() => setHovered(null)}
                onFocus={() => setHovered(i)}
                onBlur={() => setHovered(null)}
                className={cn(
                  "flex min-h-11 w-full items-center gap-3 px-2 text-left text-sm transition-opacity duration-150 sm:min-h-9",
                  hovered !== null && hovered !== i && "opacity-50",
                )}
              >
                <span aria-hidden className={cn("size-2.5 shrink-0", SHARE_SWATCHES[i % SHARE_SWATCHES.length])} />
                <span className="min-w-0 flex-1 truncate text-foreground">{s.label}</span>
                <span className="tabular-nums text-foreground">{s.value.toLocaleString("en-IN")}</span>
                <span className="w-10 text-right tabular-nums text-muted-foreground">{percentOf(s.value, sum)}</span>
              </button>
            </li>
          ))}
        </ul>
      </figcaption>
    </figure>
  );
}

const LEGEND = ["w-[62%]", "w-[48%]", "w-[70%]", "w-[55%]"];

/** The donut's shape while it loads: a ring and a short legend. */
export function ShareDonutSkeleton({ className }: { className?: string }) {
  return (
    <div aria-busy aria-label="Loading" className={cn("grid items-center gap-5 sm:grid-cols-[minmax(0,11rem)_1fr]", className)}>
      <Skeleton className="mx-auto aspect-square w-40 rounded-full sm:w-full" />
      <div className="grid gap-3">
        {LEGEND.map((w) => (
          <Skeleton key={w} className={cn("h-4", w)} />
        ))}
      </div>
    </div>
  );
}

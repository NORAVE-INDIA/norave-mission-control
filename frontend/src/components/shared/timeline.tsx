import { memo } from "react";
import type { LucideIcon } from "lucide-react";

import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

export type TimelineItem = {
  key: string;
  /** Shown in the ring; without one the ring holds a small dot. */
  icon?: LucideIcon;
  title: React.ReactNode;
  meta?: React.ReactNode;
  tone?: "default" | "danger";
};

const RING = { default: "border-border text-muted-foreground", danger: "border-danger text-danger" };
const FILLED = { default: "border-foreground bg-foreground text-background", danger: "border-danger bg-danger text-background" };

const TimelineStep = memo(function TimelineStep({ item, last }: { item: TimelineItem; last: boolean }) {
  const Icon = item.icon;
  const tone = item.tone ?? "default";
  return (
    <li className="relative flex gap-3 pb-5 last:pb-0">
      {last ? null : <span aria-hidden className="absolute top-7 bottom-0 left-3.5 w-px -translate-x-1/2 bg-border" />}
      <span aria-hidden className={cn("grid size-7 shrink-0 place-items-center rounded-full border bg-background", last ? FILLED[tone] : RING[tone])}>
        {Icon ? <Icon className="size-3.5" strokeWidth={1.75} /> : <span className="size-1.5 rounded-full bg-current" />}
      </span>
      <div className="grid min-w-0 gap-0.5 pt-1">
        <p className={cn("text-sm", tone === "danger" ? "text-danger" : "text-foreground")}>{item.title}</p>
        {item.meta ? <p className="text-xs text-muted-foreground tabular-nums">{item.meta}</p> : null}
      </div>
    </li>
  );
});

/** Steps as icons in rings joined by a line, oldest first. The last step is filled, so where things stand reads at a glance. */
export function Timeline({ items, label }: { items: TimelineItem[]; label: string }) {
  return (
    <ol aria-label={label}>
      {items.map((item, i) => (
        <TimelineStep key={item.key} item={item} last={i === items.length - 1} />
      ))}
    </ol>
  );
}

export function TimelineSkeleton({ rows = 6 }: { rows?: number }) {
  return (
    <div aria-busy aria-label="Loading" className="grid gap-5">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex gap-3">
          <Skeleton className="size-7 shrink-0 rounded-full" />
          <div className="grid flex-1 gap-1.5 pt-1">
            <Skeleton className={`h-4 ${skeletonWidth(i)}`} />
            <Skeleton className="h-2.5 w-24" />
          </div>
        </div>
      ))}
    </div>
  );
}

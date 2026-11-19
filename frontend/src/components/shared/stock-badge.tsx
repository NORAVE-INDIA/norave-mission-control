import { Layers, PackageCheck, PackageX, TriangleAlert, type LucideIcon } from "lucide-react";

import { cn } from "@/lib/utils";

export type StockState = "none" | "low" | "ok" | "no_variants";

const LABEL: Record<StockState, string> = { none: "No stock", low: "Low stock", ok: "In stock", no_variants: "No variants" };

/** The wording of each state. */
export function stockLabel(state: StockState): string {
  return LABEL[state];
}

/** The small "3 left" line for low and no stock. Empty for the quiet states. */
export function leftText(state: StockState, available?: number): string {
  if (available === undefined) return "";
  if (state === "none") return "0 left";
  if (state === "low") return `${available} left`;
  return "";
}

const STYLE: Record<StockState, string> = {
  none: "bg-danger text-background",
  low: "border-danger text-danger",
  ok: "border-border text-foreground",
  no_variants: "border-border text-muted-foreground",
};

const ICON: Record<StockState, LucideIcon> = { none: PackageX, low: TriangleAlert, ok: PackageCheck, no_variants: Layers };

/**
 * Stock at a glance. No stock is a solid mark, low stock an outlined danger mark,
 * and the words are always there so colour is never the only signal.
 */
export function StockBadge({ state, className }: { state: StockState; className?: string }) {
  const Icon = ICON[state];
  return (
    <span className={cn("inline-flex h-5 w-fit shrink-0 items-center gap-1 rounded-4xl border border-transparent px-2 text-xs font-medium whitespace-nowrap", STYLE[state], className)}>
      <Icon aria-hidden className="size-3 shrink-0" strokeWidth={2} />
      {stockLabel(state)}
    </span>
  );
}

"use client";

import { useMemo } from "react";

import { FunnelChart } from "@/components/charts/funnel-chart";
import { Skeleton } from "@/components/ui/skeleton";
import { useIsMobile } from "@/hooks/use-mobile";
import { cn } from "@/lib/utils";

import type { FunnelStep } from "../../api/schemas";

/**
 * The steps that follow one another, in order. Opening a collection is left out of the shape: many shoppers go
 * straight to a product, so it is not a step everyone passes, and drawing it would pinch the funnel shut.
 */
const PATH = ["visits", "product", "size", "bag", "checkout", "paid"] as const;
const LONG: Record<string, string> = { visits: "Visits", product: "Opened a product", size: "Picked a size", bag: "Joined or bagged", checkout: "Opened checkout", paid: "Paid" };
/** On a phone the names sit beside the shape in a narrow column, so each is one short word. */
const SHORT: Record<string, string> = { visits: "Visits", product: "Product", size: "Size", bag: "Joined", checkout: "Checkout", paid: "Paid" };

/** The funnel as a shape: how many visits reached each step on the way to a list, the bag, checkout and paying. */
export function FunnelShape({ steps, className }: { steps: readonly FunnelStep[] | undefined; className?: string }) {
  const mobile = useIsMobile();
  const data = useMemo(
    () =>
      PATH.flatMap((key) => {
        const s = steps?.find((x) => x.key === key);
        return s ? [{ label: (mobile ? SHORT : LONG)[key] ?? s.label, value: s.count }] : [];
      }),
    [steps, mobile],
  );
  if (!steps) return <FunnelShapeSkeleton className={className} />;
  const summary = data.map((d) => `${d.label} ${d.value.toLocaleString("en-IN")}`).join(", ");
  return (
    <figure aria-label={`Funnel: ${summary}`} className={cn("m-0", mobile ? "h-96" : "h-64", className)}>
      <FunnelChart
        data={data}
        orientation={mobile ? "vertical" : "horizontal"}
        color="var(--chart-1)"
        layers={3}
        gap={4}
        className="h-full w-full"
        formatValue={(v) => v.toLocaleString("en-IN")}
        formatPercentage={(p) => `${Math.round(p)}%`}
        grid={{ bands: true, bandColor: "var(--surface)", lines: true, lineColor: "var(--chart-grid)" }}
      />
    </figure>
  );
}

/** The funnel's shape while it loads: six blocks getting narrower. */
export function FunnelShapeSkeleton({ className }: { className?: string }) {
  return (
    <div aria-busy aria-label="Loading" className={cn("flex h-64 items-center gap-1", className)}>
      {["h-full", "h-[72%]", "h-[55%]", "h-[40%]", "h-[26%]", "h-[14%]"].map((h) => (
        <Skeleton key={h} className={cn("flex-1", h)} />
      ))}
    </div>
  );
}

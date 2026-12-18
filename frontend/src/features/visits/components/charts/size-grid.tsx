import { SwipeRow } from "@/components/shared/swipe-row";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

import { heatLevel, type OptionGrid } from "../../lib/demand";
import { Photo } from "./photo";

// Darker for more picks; the two darkest carry the page colour for their number.
const SHADE = ["bg-surface", "bg-chart-5 text-foreground", "bg-chart-4 text-foreground", "bg-chart-3 text-foreground", "bg-chart-2 text-background", "bg-chart-1 text-background"];

/**
 * The sizes and colours people picked as a grid: a row per product, a column per size or colour, darker where more
 * people picked. A real table underneath, so a screen reader reads it row by row. Scrolls sideways on its own when
 * there are many sizes, never the page.
 */
export function SizeGrid({ grid, rows, label, className }: { grid: OptionGrid; rows: OptionGrid["rows"]; label: string; className?: string }) {
  return (
    // The swipe row is relative, so the hidden screen reader words inside never widen the page; its edge fades when
    // more sizes sit past it.
    <SwipeRow watch={null} className={cn("block", className)}>
      <table className="w-full border-separate border-spacing-1 text-xs">
        <caption className="sr-only">{label}</caption>
        <thead>
          <tr>
            <th scope="col" className="sr-only">Product</th>
            {grid.columns.map((c) => (
              <th key={c.key} scope="col" className="min-w-12 px-1 pb-1 text-center font-normal text-muted-foreground">
                {c.value}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.slug}>
              <th scope="row" className="sticky left-0 z-10 bg-background pr-2 text-left font-normal">
                <span className="flex w-36 items-center gap-2 sm:w-52">
                  <Photo src={r.thumb} className="size-8" />
                  <span className="line-clamp-2 text-sm text-foreground">{r.name}</span>
                </span>
              </th>
              {grid.columns.map((c) => {
                const n = r.cells[c.key] ?? 0;
                return (
                  <td key={c.key} className={cn("h-9 text-center tabular-nums", SHADE[heatLevel(n, grid.max)])}>
                    {n > 0 ? n : <span className="sr-only">0</span>}
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </SwipeRow>
  );
}

const W = ["w-[55%]", "w-[70%]", "w-[48%]", "w-[65%]"];

/** The grid's shape while it loads. */
export function SizeGridSkeleton({ className }: { className?: string }) {
  return (
    <div aria-busy aria-label="Loading" className={cn("grid gap-1", className)}>
      {W.map((w) => (
        <div key={w} className="flex items-center gap-2">
          <Skeleton className="size-8 shrink-0" />
          <Skeleton className={cn("h-4 max-w-40", w)} />
          <Skeleton className="ml-auto h-9 w-1/2" />
        </div>
      ))}
    </div>
  );
}

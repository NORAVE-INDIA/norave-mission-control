import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

type KpiTileProps = {
  label: string;
  /** Formatted value; null shows the empty state. */
  value: string | null;
  hint?: string;
  emptyText?: string;
  className?: string;
};

/** One headline number. Without data it says so plainly instead of showing 0. */
export function KpiTile({ label, value, hint, emptyText = "No data yet", className }: KpiTileProps) {
  return (
    <div className={cn("flex min-w-0 flex-col gap-3 border border-border bg-background p-4 sm:p-5", className)}>
      <p className="tracking-label text-[0.65rem] uppercase text-muted-foreground">{label}</p>
      {value === null ? (
        <p className="text-sm text-muted-foreground">{emptyText}</p>
      ) : (
        <p className="font-display text-3xl leading-none text-foreground tabular-nums">{value}</p>
      )}
      {hint ? <p className="text-xs text-muted-foreground">{hint}</p> : null}
    </div>
  );
}

export function KpiTileSkeleton() {
  return (
    <div aria-hidden className="flex flex-col gap-3 border border-border p-4 sm:p-5">
      <Skeleton className="h-2.5 w-20" />
      <Skeleton className="h-7 w-28" />
      <Skeleton className="h-2.5 w-36" />
    </div>
  );
}

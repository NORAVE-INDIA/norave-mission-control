import type { LucideIcon } from "lucide-react";
import Link from "next/link";

import { Skeleton } from "@/components/ui/skeleton";
import { TitleIcon } from "@/components/shared/title-icon";
import { cn } from "@/lib/utils";

type KpiTileProps = {
  label: string;
  /** A small mark beside the label, so the tile is found at a glance. Required (E10a): no tile is words alone. */
  icon: LucideIcon;
  /** Formatted value; null shows the empty state. */
  value: string | null;
  hint?: string;
  emptyText?: string;
  /** The page this number comes from (owner rule, 2 Dec 2026: every number opens where it lives). Leave out only when
   * the person may not open that page. */
  href?: string;
  className?: string;
};

/** One headline number. Without data it says so plainly instead of showing 0. */
export function KpiTile({ href, ...tile }: KpiTileProps) {
  if (!href) return <TileBody {...tile} />;
  return (
    <Link href={href} className="block transition-colors hover:[&>div]:border-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
      <TileBody {...tile} className={cn("h-full", tile.className)} />
    </Link>
  );
}

function TileBody({ label, icon: Icon, value, hint, emptyText = "No data yet", className }: Omit<KpiTileProps, "href">) {
  return (
    <div className={cn("flex min-w-0 flex-col gap-3 border border-border bg-background p-4 sm:p-5", className)}>
      <div className="flex items-center justify-between gap-2">
        <p className="tracking-label text-[0.65rem] uppercase text-muted-foreground">{label}</p>
        <TitleIcon icon={Icon} />
      </div>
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
      <div className="flex items-center justify-between gap-2">
        <Skeleton className="h-2.5 w-20" />
        <Skeleton className="size-4" />
      </div>
      <Skeleton className="h-7 w-28" />
      <Skeleton className="h-2.5 w-36" />
    </div>
  );
}

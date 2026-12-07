import Link from "next/link";

import { RollingNumber } from "@/components/shared/rolling-number";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

export const STAT_LABEL = "text-[0.65rem] tracking-label text-muted-foreground uppercase";
export const STAT_NUMBER = "font-display text-3xl leading-none text-foreground tabular-nums";

/** One dashboard card: a small spaced label, then what it holds. An action (a switch, a link) sits beside the label. */
export function Section({ title, action, children, className }: { title: string; action?: React.ReactNode; children: React.ReactNode; className?: string }) {
  return (
    <section className={cn("grid content-start gap-3 border border-border p-4 sm:p-5", className)}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className={STAT_LABEL}>{title}</h3>
        {action}
      </div>
      {children}
    </section>
  );
}

/**
 * One figure inside a card: a spaced label over a large number, opening the page it is counted on. A plain number rolls
 * when it changes (D6), never on first show. `value` is null while it loads; `failed` says it could not.
 */
export function Stat({ href, label, value, failed, hint }: { href: string; label: React.ReactNode; value: number | React.ReactNode | null; failed?: boolean; hint?: string }) {
  return (
    <Link
      href={href}
      className="-m-1 grid content-start gap-1.5 p-1 transition-colors hover:bg-muted/40 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
    >
      <span className={STAT_LABEL}>{label}</span>
      {value !== null ? (
        typeof value === "number" ? <RollingNumber value={value} className={STAT_NUMBER} /> : value
      ) : failed ? (
        <span className="text-sm text-danger">Could not load</span>
      ) : (
        <Skeleton className="h-7 w-12" />
      )}
      {hint && value !== null ? <span className="text-xs text-muted-foreground">{hint}</span> : null}
    </Link>
  );
}

"use client";

import { motion, useReducedMotion } from "motion/react";
import Link from "next/link";
import { memo, useMemo } from "react";

import { RollingNumber } from "@/components/shared/rolling-number";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { useDays, useFunnel, useToday } from "@/features/visits/api/hooks";
import { countText } from "@/features/visits/lib/demand";
import { type FunnelRow, funnelRows } from "@/features/visits/lib/visits";
import { ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

import { Section } from "./section";

const STAT = "grid gap-1.5 p-1 -m-1 transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring";
const LABEL = "text-[0.65rem] tracking-label text-muted-foreground uppercase";
const NUMBER = "font-display text-3xl leading-none text-foreground tabular-nums";

/**
 * Store (D4): who is on the store now, the range's visits and list joins, and the funnel as one strip from a visit to
 * paid. Each part opens its page. Only for people who may look at visits.
 */
export function StoreCard({ from, to }: { from: string; to: string }) {
  const { can } = useSession();
  const allowed = can("analytics.view");
  const today = useToday(allowed);
  const days = useDays(from, to, allowed);
  const funnel = useFunnel(from, to);
  const totals = useMemo(
    () => days.data?.days.reduce((t, d) => ({ visits: t.visits + d.visits, joins: t.joins + d.joins }), { visits: 0, joins: 0 }),
    [days.data],
  );
  const rows = useMemo(() => (funnel.data ? funnelRows(funnel.data.steps) : undefined), [funnel.data]);
  if (!allowed) return null;
  return (
    <Section title="Store">
      <div className="grid grid-cols-3 gap-4">
        <Link href="/live" className={STAT}>
          <span className={cn(LABEL, "flex items-center gap-1.5")}>
            <span aria-hidden className={cn("size-1.5 rounded-full", today.data && today.data.live > 0 ? "bg-success" : "bg-muted-foreground")} />
            Live now
          </span>
          {today.data ? <RollingNumber value={today.data.live} className={NUMBER} /> : <Figure failed={!!today.error} />}
        </Link>
        <Link href="/visitors" className={STAT}>
          <span className={LABEL}>Visits</span>
          {totals ? <span className={NUMBER}>{countText(totals.visits)}</span> : <Figure failed={!!days.error} />}
        </Link>
        <Link href={can("people.view") ? "/lists" : "/demand"} className={STAT}>
          <span className={LABEL}>List joins</span>
          {totals ? <span className={NUMBER}>{countText(totals.joins)}</span> : <Figure failed={!!days.error} />}
        </Link>
      </div>
      <Link
        href="/funnel"
        aria-label="From visit to paid, open Funnel"
        className="-mx-1 mt-1 grid gap-3 border-t border-border px-1 pt-4 transition-colors hover:bg-muted/40 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        <span className={LABEL}>From visit to paid</span>
        {rows ? (
          rows.length === 0 || rows[0].count === 0 ? (
            <span className="text-sm text-muted-foreground">No visits in these days.</span>
          ) : (
            // The first step is the Visits above, so the strip starts at the step after it.
            <ol className="grid grid-cols-2 gap-x-4 gap-y-4 sm:grid-cols-5">
              {rows.slice(1).map((r, i) => (
                <Step key={r.key} row={r} index={i} />
              ))}
            </ol>
          )
        ) : funnel.error ? (
          <span className="text-sm text-danger">The funnel could not load just now.</span>
        ) : (
          <StripSkeleton />
        )}
      </Link>
    </Section>
  );
}

function Figure({ failed }: { failed: boolean }) {
  return failed ? <span className="text-sm text-danger">Could not load</span> : <Skeleton className="h-7 w-12" />;
}

const Step = memo(function Step({ row, index }: { row: FunnelRow; index: number }) {
  const reduce = useReducedMotion();
  return (
    <li className="grid content-start gap-1.5">
      <span className="truncate text-xs text-muted-foreground">{row.label}</span>
      <span className="font-display text-xl leading-none text-foreground tabular-nums">{countText(row.count)}</span>
      <span className="h-1.5 bg-surface" aria-hidden>
        <motion.span
          className="block h-full origin-left bg-foreground"
          initial={{ scaleX: reduce ? row.bar / 100 : 0 }}
          animate={{ scaleX: row.bar / 100 }}
          transition={{ duration: 0.6, ease, delay: reduce ? 0 : index * 0.06 }}
        />
      </span>
      <span className="text-[0.7rem] text-muted-foreground tabular-nums">
        {row.kept}% {row.keptOf === "visits" ? "of visits" : "carried on"}
      </span>
    </li>
  );
});

function StripSkeleton() {
  return (
    <div role="status" aria-label="Loading the funnel" className="grid grid-cols-2 gap-4 sm:grid-cols-5">
      {Array.from({ length: 5 }, (_, i) => (
        <div key={i} className="grid gap-1.5">
          <Skeleton className={cn("h-3", skeletonWidth(i))} />
          <Skeleton className="h-5 w-10" />
          <Skeleton className="h-1.5 w-full" />
        </div>
      ))}
    </div>
  );
}

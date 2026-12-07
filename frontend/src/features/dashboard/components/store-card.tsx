"use client";

import Link from "next/link";
import { useMemo } from "react";

import { RollingNumber } from "@/components/shared/rolling-number";
import { Skeleton } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { useDays, useFunnel, useToday } from "@/features/visits/api/hooks";
import { FunnelShape, FunnelShapeSkeleton } from "@/features/visits/components/charts/funnel-shape";
import { countText } from "@/features/visits/lib/demand";
import { cn } from "@/lib/utils";

import { Section } from "./section";

const STAT = "grid gap-1.5 p-1 -m-1 transition-colors hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring";
const LABEL = "text-[0.65rem] tracking-label text-muted-foreground uppercase";
const NUMBER = "font-display text-3xl leading-none text-foreground tabular-nums";

/**
 * Store (D4): who is on the store now, the range's visits and list joins, and the funnel from a visit to
 * paid, drawn as the Funnel page's own shape. Each part opens its page. Only for people who may look at visits.
 */
export function StoreCard({ from, to }: { from: string; to: string }) {
  const { can } = useSession();
  const allowed = can("analytics.view");
  const today = useToday(allowed);
  const days = useDays(from, to, allowed);
  const funnel = useFunnel(from, to, allowed);
  const totals = useMemo(
    () => days.data?.days.reduce((t, d) => ({ visits: t.visits + d.visits, joins: t.joins + d.joins }), { visits: 0, joins: 0 }),
    [days.data],
  );
  if (!allowed) return null;
  return (
    // Older days' numbers stay on screen while new ones load, so they dim like the Sales card's.
    <Section title="Store" className={cn("transition-opacity", (days.isPlaceholderData || funnel.isPlaceholderData) && "opacity-80")}>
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
        {funnel.data ? (
          funnel.data.steps[0]?.count ? (
            <FunnelShape steps={funnel.data.steps} />
          ) : (
            <span className="text-sm text-muted-foreground">No visits in these days.</span>
          )
        ) : funnel.error ? (
          <span className="text-sm text-danger">The funnel could not load just now.</span>
        ) : (
          <FunnelShapeSkeleton />
        )}
      </Link>
    </Section>
  );
}

function Figure({ failed }: { failed: boolean }) {
  return failed ? <span className="text-sm text-danger">Could not load</span> : <Skeleton className="h-7 w-12" />;
}

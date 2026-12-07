"use client";

import Link from "next/link";
import { useMemo } from "react";

import { RollingNumber } from "@/components/shared/rolling-number";
import { useSession } from "@/features/auth/components/session-provider";
import { useAccountCounts } from "@/features/people/api/hooks";
import { useDays, useFunnel, useToday } from "@/features/visits/api/hooks";
import { FunnelShape, FunnelShapeSkeleton } from "@/features/visits/components/charts/funnel-shape";
import { countText } from "@/features/visits/lib/demand";
import { cn } from "@/lib/utils";

import { Section, Stat, STAT_LABEL, STAT_NUMBER } from "./section";

/**
 * Store (D4): who is on the store now, the range's visits and list joins, every shopper account (D5), and the funnel
 * from a visit to paid, drawn as the Funnel page's own shape. Each part opens its page. Only for people who may look at visits.
 */
export function StoreCard({ from, to }: { from: string; to: string }) {
  const { can } = useSession();
  const allowed = can("analytics.view");
  const today = useToday(allowed);
  const days = useDays(from, to, allowed);
  const funnel = useFunnel(from, to, allowed);
  const people = can("people.view");
  const accounts = useAccountCounts(allowed && people);
  const totals = useMemo(
    () => days.data?.days.reduce((t, d) => ({ visits: t.visits + d.visits, joins: t.joins + d.joins }), { visits: 0, joins: 0 }),
    [days.data],
  );
  if (!allowed) return null;
  return (
    // Older days' numbers stay on screen while new ones load, so they dim like the Sales card's.
    <Section title="Store" className={cn("transition-opacity", (days.isPlaceholderData || funnel.isPlaceholderData) && "opacity-80")}>
      <div className={cn("grid grid-cols-2 gap-4", people ? "sm:grid-cols-4" : "sm:grid-cols-3")}>
        <Stat
          href="/live"
          label={
            <span className="flex items-center gap-1.5">
              <span aria-hidden className={cn("size-1.5 rounded-full", today.data && today.data.live > 0 ? "bg-success" : "bg-muted-foreground")} />
              Live now
            </span>
          }
          value={today.data ? <RollingNumber value={today.data.live} className={STAT_NUMBER} /> : null}
          failed={!!today.error}
        />
        <Stat href="/visitors" label="Visits" value={totals ? countText(totals.visits) : null} failed={!!days.error} />
        <Stat href={people ? "/lists" : "/demand"} label="List joins" value={totals ? countText(totals.joins) : null} failed={!!days.error} />
        {people ? (
          // Every account so far, not only these days: a shopper account is kept, so its count only grows.
          <Stat
            href="/people"
            label="Accounts"
            value={accounts.data ? countText(accounts.data.total) : null}
            failed={!!accounts.error}
            hint={accounts.data ? (accounts.data.today === 0 ? "None new today" : `${countText(accounts.data.today)} new today`) : undefined}
          />
        ) : null}
      </div>
      <Link
        href="/funnel"
        aria-label="From visit to paid, open Funnel"
        className="-mx-1 mt-1 grid gap-3 border-t border-border px-1 pt-4 transition-colors hover:bg-muted/40 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        <span className={STAT_LABEL}>From visit to paid</span>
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

"use client";

import { BellPlus, Radio, TrendingUp, Users } from "lucide-react";

import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { useSession } from "@/features/auth/components/session-provider";

import { useToday } from "../api/hooks";
import { countText } from "../lib/demand";

/** The four store cards on the dashboard: Live now, Visitors today, List joins today and Top product today. Only for people who may look at visits. */
export function TodayCards() {
  const { can } = useSession();
  const allowed = can("analytics.view");
  const today = useToday(allowed);
  if (!allowed) return null;
  if (!today.data) {
    return today.error ? (
      <>
        <KpiTile href="/live" label="Live now" icon={Radio} value={null} emptyText="Could not load" />
        <KpiTile href="/visitors" label="Visitors today" icon={Users} value={null} emptyText="Could not load" />
        <KpiTile href={can("people.view") ? "/lists" : "/demand"} label="List joins today" icon={BellPlus} value={null} emptyText="Could not load" />
        <KpiTile href="/demand" label="Top product today" icon={TrendingUp} value={null} emptyText="Could not load" />
      </>
    ) : (
      <>
        {[0, 1, 2, 3].map((i) => (
          <KpiTileSkeleton key={i} />
        ))}
      </>
    );
  }
  const d = today.data;
  return (
    <>
      <KpiTile href="/live" label="Live now" icon={Radio} value={countText(d.live)} hint={d.live === 1 ? "person on the store" : "people on the store"} />
      <KpiTile href="/visitors" label="Visitors today" icon={Users} value={countText(d.visitors)} />
      <KpiTile href={can("people.view") ? "/lists" : "/demand"} label="List joins today" icon={BellPlus} value={countText(d.joins)} />
      <KpiTile href="/demand" label="Top product today" icon={TrendingUp} value={d.top_product?.name ?? null} emptyText="No product opened yet" hint={d.top_product ? `${countText(d.top_product.visits)} ${d.top_product.visits === 1 ? "visit" : "visits"}` : undefined} />
    </>
  );
}

"use client";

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
        <KpiTile label="Live now" value={null} emptyText="Could not load" />
        <KpiTile label="Visitors today" value={null} emptyText="Could not load" />
        <KpiTile label="List joins today" value={null} emptyText="Could not load" />
        <KpiTile label="Top product today" value={null} emptyText="Could not load" />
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
      <KpiTile label="Live now" value={countText(d.live)} hint={d.live === 1 ? "person on the store" : "people on the store"} />
      <KpiTile label="Visitors today" value={countText(d.visitors)} />
      <KpiTile label="List joins today" value={countText(d.joins)} />
      <KpiTile label="Top product today" value={d.top_product?.name ?? null} emptyText="No product opened yet" hint={d.top_product ? `${countText(d.top_product.visits)} ${d.top_product.visits === 1 ? "visit" : "visits"}` : undefined} />
    </>
  );
}

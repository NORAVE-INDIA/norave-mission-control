"use client";

import { LifeBuoy } from "lucide-react";

import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { useSession } from "@/features/auth/components/session-provider";
import { countText } from "@/features/visits/lib/demand";

import { useTicketCounts } from "../api/hooks";
import type { TicketCounts } from "../api/schemas";

/** The tile's hint: how many are late on the month's clock, or that nothing is. */
export function complaintsHint(c: TicketCounts): string {
  if (c.open === 0) return "Nothing waiting";
  if (c.red > 0) return `${countText(c.red)} past four weeks`;
  if (c.amber > 0) return `${countText(c.amber)} past three weeks`;
  return "All within three weeks";
}

/**
 * Open complaints on the dashboard (S10a1-3). Everyone who sees orders sees the count; people who answer them
 * (support.view) open Complaints from it.
 */
export function ComplaintsTile() {
  const { can } = useSession();
  const counts = useTicketCounts(can("orders.view"));
  if (!can("orders.view")) return null;
  if (counts.isPending) return <KpiTileSkeleton />;
  return (
    <KpiTile
      href={can("support.view") ? "/complaints" : undefined}
      label="Open complaints"
      icon={LifeBuoy}
      value={counts.data ? countText(counts.data.open) : null}
      hint={counts.data ? complaintsHint(counts.data) : undefined}
      emptyText="Could not load"
      className="h-full"
    />
  );
}

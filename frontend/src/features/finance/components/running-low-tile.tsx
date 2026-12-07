"use client";

import { PackageOpen } from "lucide-react";

import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { useSession } from "@/features/auth/components/session-provider";
import { countText } from "@/features/visits/lib/demand";

import { useRunningLow } from "../api/purchase-orders";

/** Sizes at or under their low stock line now, on the dashboard; it opens that list on Purchase orders. */
export function RunningLowTile() {
  const { can } = useSession();
  const allowed = can("purchases.view");
  const low = useRunningLow(allowed);
  if (!allowed) return null;
  if (low.isPending) return <KpiTileSkeleton />;
  return (
    <KpiTile
      href="/purchase-orders?view=low"
      label="Sizes running low"
      icon={PackageOpen}
      value={low.data ? countText(low.data.items.length) : null}
      emptyText="Could not load"
      hint={low.data ? "At or under their line, now" : undefined}
    />
  );
}

"use client";

import { ScanBarcode } from "lucide-react";
import Link from "next/link";

import { KpiTile } from "@/components/shared/kpi-tile";
import { useSession } from "@/features/auth/components/session-provider";
import { countText } from "@/features/visits/lib/demand";

import { useBarcodes } from "../api/hooks";

/**
 * Sizes still without a barcode, on the dashboard (Phase 1): it opens the Barcodes page on No barcode, and is gone once
 * every size has one, so it never takes room to say all is well. It shows nothing while it loads either: a tile that is
 * usually absent never flashes in and out of the grid.
 */
export function BarcodesTile() {
  const { can } = useSession();
  const allowed = can("catalog.view");
  const list = useBarcodes("tab=none&size=10", allowed);
  const none = list.data?.counts.none ?? 0;
  if (!allowed || !list.data || none === 0) return null;
  return (
    <Link href="/barcodes?tab=none" className="block transition-colors hover:[&>div]:border-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
      <KpiTile label="Sizes without a barcode" icon={ScanBarcode} value={countText(none)} hint="Labels and scanning need one" className="h-full" />
    </Link>
  );
}

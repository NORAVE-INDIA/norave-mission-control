"use client";

import type { LucideIcon } from "lucide-react";
import { AlarmClock, CalendarRange, IndianRupee, Package, RotateCcw, ShoppingBag, Truck } from "lucide-react";

import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { useSession } from "@/features/auth/components/session-provider";
import { countOf, countText } from "@/features/visits/lib/demand";
import { formatPaise } from "@/lib/money";

import { useOrdersToday } from "../api/hooks";
import { REFUNDS_LIST } from "../lib/orders";

const NO_MONEY = "Only owners, admins and finance see money";

/** Each tile and the Orders tab its number comes from. */
const TILES: { label: string; icon: LucideIcon; href: string }[] = [
  { label: "Orders today", icon: ShoppingBag, href: "/orders" },
  { label: "Money in today", icon: IndianRupee, href: "/orders" },
  { label: "Money this month", icon: CalendarRange, href: "/orders" },
  { label: "To pack", icon: Package, href: "/orders?status=paid" },
  { label: "Late", icon: AlarmClock, href: "/orders?status=paid" },
  { label: "Long on the road", icon: Truck, href: "/orders?status=shipped" },
  { label: "Refunds", icon: RotateCcw, href: `/orders?status=${REFUNDS_LIST}` },
];

/** The dashboard's seven order tiles (S9a-4). Everyone who sees orders sees the counts; the amounts come only for
 * money.view, and the others are told why in the tile. Test orders never count as money in. */
export function OrderTiles() {
  const { can } = useSession();
  const allowed = can("orders.view");
  const today = useOrdersToday(allowed);
  if (!allowed) return null;
  if (!today.data) {
    return (
      <>
        {TILES.map((t) =>
          today.error ? <KpiTile key={t.label} href={t.href} label={t.label} icon={t.icon} value={null} emptyText="Could not load" /> : <KpiTileSkeleton key={t.label} />,
        )}
      </>
    );
  }
  const d = today.data;
  const money = (paise: number | null) => (paise === null ? null : formatPaise(paise));
  const [orders, moneyIn, month, toPack, late, onRoad, refunds] = TILES;
  return (
    <>
      <KpiTile {...orders} value={countText(d.orders)} hint="Paid today, test orders left out" />
      <KpiTile {...moneyIn} value={money(d.money_paise)} emptyText={NO_MONEY} hint={d.money_paise === null ? undefined : "Before refunds"} />
      <KpiTile {...month} value={money(d.month_paise)} emptyText={NO_MONEY} hint={d.month_paise === null ? undefined : "Before refunds"} />
      <KpiTile {...toPack} value={countText(d.to_pack)} hint={d.to_pack === 0 ? "Nothing waiting" : `The oldest paid ${waited(d.oldest_wait_days)}`} />
      <KpiTile {...late} value={countText(d.late)} hint="Past their leave-by day, first in To pack" />
      <KpiTile {...onRoad} value={countText(d.on_road_long)} hint={`Dispatched over ${d.road_days} days ago, not delivered`} />
      <KpiTile
        {...refunds}
        value={d.refunds_paise === null ? countText(d.refunds) : formatPaise(d.refunds_paise)}
        hint={d.refunds_paise === null ? "In the last 7 days" : `${countOf(d.refunds, "refund", "refunds")} in the last 7 days`}
      />
    </>
  );
}

/** "today", "yesterday" or "4 days ago", counted in IST days. */
export function waited(days: number): string {
  if (days <= 0) return "today";
  if (days === 1) return "yesterday";
  return `${countText(days)} days ago`;
}

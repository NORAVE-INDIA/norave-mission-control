"use client";

import { ArrowLeftRight, Ban, List, Pause, type LucideIcon } from "lucide-react";

import { PillGroup } from "@/components/shared/pill-group";
import { SwipeRow } from "@/components/shared/swipe-row";

import { TABS, TAB_GROUPS } from "../lib/orders";
import { STATUS_ICONS } from "./order-parts";

/** One icon per tab: the status's own, and for the lists that are not a status their own. */
const ICONS: Record<string, LucideIcon> = { ...STATUS_ICONS, cancel_requested: Ban, held: Pause, returns: ArrowLeftRight, "": List };

type OrderTabsProps = {
  value: string;
  /** How many orders are in each list, by its value; a list without a count shows none. */
  counts?: Record<string, number>;
  onChange: (value: string) => void;
};

/** The Orders lists. On a phone one row that slides sideways, the chosen one kept in view; from tablet width two named
 * groups: Sending, then Delivered and closed. */
export function OrderTabs({ value, counts, onChange }: OrderTabsProps) {
  // The counts widen the pills when they arrive, so the row slides again then. All, the list the page opens on, leaves
  // the row at its start, so To pack shows first.
  const counted = counts !== undefined;
  return (
    <SwipeRow watch={value ? `${value}:${counted}` : null} className="gap-1.5 md:flex-wrap md:gap-x-6 md:gap-y-3 md:overflow-visible md:pr-0 md:[mask-image:none]">
      {TAB_GROUPS.map((g) => (
        <div key={g.group} className="flex shrink-0 flex-col gap-1.5 md:shrink">
          <span aria-hidden className="tracking-label hidden text-[0.62rem] uppercase text-muted-foreground md:block">
            {g.label}
          </span>
          <PillGroup
            label={`Orders: ${g.label}`}
            options={TABS.filter((t) => t.group === g.group).map((t) => ({ value: t.value, label: t.label, icon: ICONS[t.value], count: t.value ? counts?.[t.value] : undefined }))}
            value={value}
            onChange={onChange}
            className="flex-nowrap md:flex-wrap [&>button]:shrink-0"
          />
        </div>
      ))}
    </SwipeRow>
  );
}

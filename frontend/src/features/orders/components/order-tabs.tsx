"use client";

import { useEffect, useRef } from "react";
import { ArrowLeftRight, Ban, List, Pause, type LucideIcon } from "lucide-react";

import { PillGroup } from "@/components/shared/pill-group";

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
  const row = useRef<HTMLDivElement>(null);
  // The counts widen the pills when they arrive, so the row slides again then; never on a later refresh of them.
  const counted = counts !== undefined;
  useEffect(() => {
    // Opened on a list far along the row (a link to Refunded or Returned), the row slides to it; a list already in
    // full view never moves the row under the finger. Only the row moves, never the page. All, the list the page
    // opens on, leaves the row at its start, so To pack shows first.
    const strip = row.current;
    const on = strip?.querySelector<HTMLElement>('[aria-pressed="true"]');
    if (!value || !strip || !on || strip.scrollWidth <= strip.clientWidth) return;
    const seen = on.offsetLeft >= strip.scrollLeft && on.offsetLeft + on.offsetWidth <= strip.scrollLeft + strip.clientWidth;
    if (!seen) strip.scrollLeft = on.offsetLeft - (strip.clientWidth - on.offsetWidth) / 2;
  }, [value, counted]);
  return (
    // On a phone the right edge fades, so more lists always show past it, and the end padding lets the last one
    // slide clear of the fade.
    <div
      ref={row}
      className="relative flex min-w-0 gap-1.5 overflow-x-auto overscroll-x-contain pr-8 [mask-image:linear-gradient(to_left,transparent,black_2rem)] [scrollbar-width:none] md:flex-wrap md:gap-x-6 md:gap-y-3 md:overflow-visible md:pr-0 md:[mask-image:none]"
    >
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
    </div>
  );
}

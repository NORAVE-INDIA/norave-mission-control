"use client";

import { ListFilter } from "lucide-react";

import { BarList, BarListSkeleton } from "@/components/charts/bar-list";
import { Panel } from "@/components/shared/panel";
import { env } from "@/lib/env";

import type { DemandFilter } from "../api/schemas";
import { countOf } from "../lib/demand";

/** The most choices the panel draws, so the bars stay readable and under the list motion limit. */
const SHOWN = 8;

/** The store's shop page with one filter choice on, as shoppers saw it. */
export function storeFilterHref(base: string, query: string): string {
  return `${base}/shop${query ? `?${query}` : ""}`;
}

/**
 * What shoppers filter by (19e): the prices, deals, sell states, least discounts, sizes and colours they set on the
 * store's lists, as bars by visits. A bar opens the store's shop page with that choice on, in a new tab.
 */
export function FiltersPanel({ rows }: { rows: DemandFilter[] | undefined }) {
  const shown = rows?.slice(0, SHOWN);
  return (
    <Panel title="What shoppers filter by" icon={ListFilter} description="Prices, deals, sizes and more that people set on the shop and collections. Tap one to see it on the store.">
      {!shown ? (
        <BarListSkeleton />
      ) : shown.length === 0 ? (
        <p className="py-6 text-sm text-muted-foreground">Nobody filtered a list in these days.</p>
      ) : (
        <BarList
          label="What shoppers filter by"
          items={shown.map((f) => ({ key: `${f.kind}:${f.query}`, label: f.label, value: f.visits, valueText: countOf(f.visits, "visit", "visits") }))}
          onSelect={(key) => {
            const f = shown.find((x) => `${x.kind}:${x.query}` === key);
            if (f) window.open(storeFilterHref(env.NEXT_PUBLIC_STORE_URL, f.query), "_blank", "noopener,noreferrer");
          }}
        />
      )}
    </Panel>
  );
}

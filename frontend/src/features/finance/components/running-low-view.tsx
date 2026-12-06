"use client";

import { PackageCheck, PackagePlus } from "lucide-react";
import Link from "next/link";
import { useId } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/lib/api/client";

import { type LowSize, useRunningLow } from "../api/purchase-orders";
import { sizeName } from "./po-lines";
import type { Draft } from "./po-sheet";

/** One maker's sizes running low; sizes with no maker on record come last. */
type Group = { vendorId: string; vendorName: string; sizes: LowSize[] };

function groupsOf(items: LowSize[]): Group[] {
  const out: Group[] = [];
  for (const z of items) {
    const last = out.at(-1);
    if (last && last.vendorId === z.vendor_id) last.sizes.push(z);
    else out.push({ vendorId: z.vendor_id, vendorName: z.vendor_name, sizes: [z] });
  }
  return out;
}

/** A new draft to the maker with each size that still needs pieces, at how many bring it back above its line. */
export function orderMoreDraft(g: Group): Draft {
  return {
    vendor_id: g.vendorId,
    batch_id: "",
    expected_on: "",
    note: "",
    lines: g.sizes.filter((z) => z.suggest > 0).map((z) => ({ variant_id: z.variant_id, quantity: String(z.suggest), price: z.start_price_paise })),
  };
}

function SizeCell({ z }: { z: LowSize }) {
  return (
    <span className="grid min-w-0">
      <Link href={`/products/${z.product_id}`} className="truncate text-sm text-foreground underline-offset-4 hover:underline">
        {sizeName(z)}
      </Link>
      <span className="font-mono text-xs text-muted-foreground">{z.sku}</span>
    </span>
  );
}

function Advice({ z }: { z: LowSize }) {
  return z.suggest > 0 ? (
    <span className="text-sm text-foreground tabular-nums">{z.suggest} more</span>
  ) : (
    <span className="text-xs text-muted-foreground">Covered by what is on order</span>
  );
}

const COLUMNS: Column<LowSize>[] = [
  { id: "size", header: "Size", cell: (z) => <SizeCell z={z} /> },
  { id: "left", header: "Left", className: "text-right", cell: (z) => <span className="text-sm tabular-nums">{z.available}</span> },
  { id: "line", header: "Low at", className: "text-right", cell: (z) => <span className="text-sm tabular-nums">{z.line}</span> },
  { id: "sold", header: "Sold in 30 days", className: "text-right", cell: (z) => <span className="text-sm tabular-nums">{z.sold_30}</span> },
  { id: "on", header: "On order", className: "text-right", cell: (z) => <span className="text-sm tabular-nums">{z.on_order}</span> },
  { id: "order", header: "To order", className: "text-right", cell: (z) => <Advice z={z} /> },
];

/** A size on a phone: the name, then each number in words. */
function LowCard({ z }: { z: LowSize }) {
  return (
    <div className="grid gap-1">
      <span className="flex items-baseline justify-between gap-3">
        <SizeCell z={z} />
        <Advice z={z} />
      </span>
      <span className="text-xs text-muted-foreground tabular-nums">
        {`${z.available} left, low at ${z.line}, ${z.sold_30} sold in 30 days, ${z.on_order} on order`}
      </span>
    </div>
  );
}

function GroupBlock({ g, canOrder, onOrderMore }: { g: Group; canOrder: boolean; onOrderMore: (d: Draft) => void }) {
  const needs = g.sizes.some((z) => z.suggest > 0);
  const title = g.vendorName || "No maker on record";
  const headingId = useId();
  return (
    <section aria-labelledby={headingId} className="grid gap-2">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="grid">
          <h2 id={headingId} className="text-xs tracking-[0.2em] text-muted-foreground uppercase">
            {title}
          </h2>
          {!g.vendorName ? (
            <p className="text-xs text-muted-foreground">No earlier order or purchase cost names an active maker.{canOrder ? " Choose one on the order." : ""}</p>
          ) : null}
        </div>
        {canOrder && needs ? (
          <Button type="button" variant="outline" className="h-11 gap-2 sm:h-9" aria-label={`Order more, ${title}`} onClick={() => onOrderMore(orderMoreDraft(g))}>
            <PackagePlus aria-hidden strokeWidth={1.5} />
            Order more
          </Button>
        ) : !needs ? (
          <p className="text-xs text-muted-foreground">What is on order covers these.</p>
        ) : null}
      </div>
      <div className="border border-border">
        <EntityTable label={`Running low, ${title}`} columns={COLUMNS} rows={g.sizes} rowKey={(z) => z.variant_id} renderCard={(z) => <LowCard z={z} />} />
      </div>
    </section>
  );
}

/** The view while it loads, in its shape: a maker's heading over a table. */
export function RunningLowSkeleton() {
  return (
    <div aria-busy aria-label="Loading the sizes running low" className="border border-border">
      <EntityTableSkeleton columns={6} />
    </div>
  );
}

/**
 * Running low (12c): ready to ship sizes whose stock free to sell is at or under their low stock line (the one the
 * store's "few left" uses), one maker's together, with what is on order. Order more starts a draft to that maker.
 */
export function RunningLowView({ onOrderMore }: { onOrderMore: (d: Draft) => void }) {
  const low = useRunningLow(true);
  if (low.isPending) return <RunningLowSkeleton />;
  // A failed refresh keeps what was read; only a list that never loaded says so here.
  if (low.error && !low.data) {
    return (
      <div className="grid gap-3">
        <p role="alert" className="text-sm text-danger">
          {errorMessage(low.error)}
        </p>
        <Button variant="outline" className="h-11 w-fit sm:h-9" onClick={() => void low.refetch()}>
          Try again
        </Button>
      </div>
    );
  }
  if (!low.data) return <RunningLowSkeleton />;
  if (low.data.items.length === 0) {
    return (
      <div className="border border-border">
        <EmptyState icon={PackageCheck} title="Nothing is running low" text="Ready to ship sizes show here once what is left to sell reaches their low stock line." />
      </div>
    );
  }
  return (
    <div className="grid gap-6">
      <p className="text-sm text-muted-foreground">
        Ready to ship sizes at or under their low stock line, the one the store uses for few left.{" "}
        {low.data.can_order ? "Order more starts a draft to the maker with enough to bring each back above it." : "Owners, admins and finance order more."}
      </p>
      {groupsOf(low.data.items).map((g) => (
        <GroupBlock key={g.vendorId || "none"} g={g} canOrder={low.data.can_order} onOrderMore={onOrderMore} />
      ))}
    </div>
  );
}

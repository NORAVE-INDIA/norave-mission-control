"use client";

import Link from "next/link";
import { memo } from "react";

import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { useBarcodes } from "@/features/barcodes/api/hooks";
import { useBatches } from "@/features/batches/api/hooks";
import type { Batch, BatchState } from "@/features/batches/api/schemas";
import { BatchStateBadge, DispatchClock, ReservedBar } from "@/features/batches/components/batch-parts";
import { usePurchaseOrders, useRunningLow } from "@/features/finance/api/purchase-orders";
import { countText } from "@/features/visits/lib/demand";
import { cn } from "@/lib/utils";

import { MorePanel } from "./more-panel";
import { Section, Stat } from "./section";

/** Batches someone is waiting on: taking pre-orders, closed, being made or ready to send. */
const MOVING: readonly BatchState[] = ["open", "closed", "being_made", "ready"];
/** Each figure in the batches line opens the list it counts. */
const LINE_LINK =
  "-my-3.5 inline py-3.5 underline decoration-border-strong underline-offset-4 transition-colors hover:text-foreground hover:decoration-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring sm:my-0 sm:py-0";
/** The most batches the card draws; the rest are one tap away on Batches. */
const SHOWN = 4;
const ON_THE_WAY = { state: "ordered", q: "", page: 1, size: 10 } as const;
// shortcut: the newest 100 batches, moving ones first (planned among them), so past 100 planned or moving batches
// some moving ones go unlisted; ask the route for show=moving (planned included) if NORAVÉ ever runs that many.
const BATCH_PAGE = 100;

/**
 * Stock and batches (D5): what is happening to supply right now, whatever days are picked above. The moving batches
 * with how many are reserved and when they go out, then sizes running low, purchase orders on the way and sizes
 * without a barcode, each line only for the people who may open its page.
 */
export function StockCard() {
  const { can } = useSession();
  const purchases = can("purchases.view");
  const catalog = can("catalog.view");
  const batches = useBatches("", 1, BATCH_PAGE);
  const low = useRunningLow(purchases);
  const ordered = usePurchaseOrders(ON_THE_WAY, purchases);
  const barcodes = useBarcodes("tab=none&size=10", catalog);
  if (!can("batches.view")) return null;
  const moving = batches.data?.items.filter((b) => MOVING.includes(b.state));
  const t = batches.data?.totals;
  return (
    <Section
      title="Stock and batches"
      className="lg:only:col-span-2"
      action={
        <span className="flex items-center gap-3">
          {moving && moving.length > SHOWN ? (
            <MorePanel title="Stock and batches" href="/batches" openLabel="Open Batches">
              <ul className="grid divide-y divide-border">
                {/* Every moving batch can be a long list, so these bars draw at once instead of all growing together. */}
                {moving.map((b) => (
                  <BatchRow key={b.id} batch={b} still />
                ))}
              </ul>
            </MorePanel>
          ) : null}
          <Link href="/batches" className="text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
            Open Batches
          </Link>
        </span>
      }
    >
      {t ? (
        <p className="text-sm text-muted-foreground">
          <Link href="/batches?show=open" className={LINE_LINK}>
            {countText(t.open)} taking pre-orders
          </Link>
          ,{" "}
          <Link href="/batches?show=moving" className={LINE_LINK}>
            {countText(t.reserved)} {t.reserved === 1 ? "piece" : "pieces"} reserved
          </Link>
          {t.due > 0 ? (
            <>
              ,{" "}
              <Link href="/batches?show=due" className={cn(LINE_LINK, "text-danger hover:text-danger")}>
                {countText(t.due)} due soon or late
              </Link>
            </>
          ) : null}
        </p>
      ) : null}
      {moving ? (
        moving.length === 0 ? (
          <p className="text-sm text-muted-foreground">No batch is moving now.</p>
        ) : (
          <ul className="grid divide-y divide-border">
            {moving.slice(0, SHOWN).map((b) => (
              <BatchRow key={b.id} batch={b} />
            ))}
          </ul>
        )
      ) : batches.error ? (
        <p className="text-sm text-danger">Batches could not load just now.</p>
      ) : (
        <BatchRowsSkeleton />
      )}
      {moving && moving.length > SHOWN ? (
        <p className="text-xs text-muted-foreground">
          {SHOWN} of {moving.length} shown. More, at the top of this card, lists every one.
        </p>
      ) : null}
      {purchases || catalog ? (
        <div className="mt-1 grid grid-cols-2 gap-4 border-t border-border pt-4 sm:grid-cols-3">
          {purchases ? (
            <>
              <Stat href="/purchase-orders?view=low" label="Sizes running low" value={low.data ? low.data.items.length : null} failed={!!low.error} hint="At or under their line" />
              <Stat href="/purchase-orders?state=ordered" label="Orders on the way" value={ordered.data ? ordered.data.total : null} failed={!!ordered.error} hint="Ordered from makers" />
            </>
          ) : null}
          {catalog ? (
            <Stat
              href="/barcodes?tab=none"
              label="Without a barcode"
              value={barcodes.data ? barcodes.data.counts.none : null}
              failed={!!barcodes.error}
              hint={barcodes.data?.counts.none ? "Labels and scanning need one" : "Every size has one"}
            />
          ) : null}
        </div>
      ) : null}
    </Section>
  );
}

const BatchRow = memo(function BatchRow({ batch: b, still }: { batch: Batch; still?: boolean }) {
  return (
    <li>
      <Link
        href={`/batches/${b.id}`}
        className="-mx-1 grid grid-cols-[minmax(0,1fr)_auto] items-start gap-x-4 gap-y-2.5 px-1 py-3 transition-colors hover:bg-muted/40 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        <span className="grid min-w-0 gap-1">
          <span className="truncate text-sm text-foreground">{b.product_name}</span>
          <span className="flex items-center gap-2 text-xs whitespace-nowrap text-muted-foreground">
            {b.label}
            <BatchStateBadge state={b.state} />
          </span>
        </span>
        <span className="text-right">
          <DispatchClock batch={b} />
        </span>
        {/* The bar takes the whole width under the name, so it never crowds the dates in a half width card. */}
        <ReservedBar batch={b} still={still} className="col-span-2" />
      </Link>
    </li>
  );
});

function BatchRowsSkeleton() {
  return (
    <div role="status" aria-label="Loading batches" className="grid divide-y divide-border">
      {Array.from({ length: 3 }, (_, i) => (
        <div key={i} className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-2.5 py-3">
          <span className="grid gap-1.5">
            <Skeleton className={cn("h-4", skeletonWidth(i))} />
            <Skeleton className="h-3 w-24" />
          </span>
          <Skeleton className="h-4 w-20" />
          <Skeleton className="col-span-2 h-1 w-full" />
        </div>
      ))}
    </div>
  );
}

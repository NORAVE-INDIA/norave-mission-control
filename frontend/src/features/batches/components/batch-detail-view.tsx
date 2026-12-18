"use client";

import { NewsPart } from "@/features/news/components/news-bits";
import Link from "next/link";
import { Suspense, useState } from "react";
import { BellRing, Bookmark, Hash, History, Ruler, TrendingUp } from "lucide-react";

import { type Column, EntityTable } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { Panel } from "@/components/shared/panel";
import { Button, buttonVariants } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { formatStamp } from "@/lib/format";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { BatchOrders } from "@/features/orders/components/batch-orders";
import { BISNote } from "@/features/finance/components/vendor-licences";
import { marginHref } from "@/features/finance/lib/margin";

import { useBatch } from "../api/hooks";
import type { BatchAction, BatchDetail, BatchNumber, BatchSize } from "../api/schemas";
import { ACTION_WORDS, areReserved, dayLabel, sizeLabel } from "../lib/batch";
import { BatchActionDialog } from "./batch-action-dialog";
import { BatchStateBadge, DispatchClock, ReservedBar } from "./batch-parts";
import { BatchPlanDialog } from "./batch-plan-dialog";

const SIZE_COLUMNS: Column<BatchSize>[] = [
  { id: "size", header: "Size", cell: (s) => <span className="text-sm text-foreground">{sizeLabel(s.size, s.colour)}</span> },
  { id: "sku", header: "SKU", cell: (s) => <span className="font-mono text-xs text-muted-foreground">{s.sku}</span> },
  { id: "held", header: "Reserved", cell: (s) => <span className="text-sm text-foreground tabular-nums">{s.held}</span> },
];

const NUMBER_COLUMNS: Column<BatchNumber>[] = [
  { id: "no", header: "Number", cell: (n) => <span className="text-sm font-medium text-foreground tabular-nums">{String(n.no).padStart(2, "0")}</span> },
  { id: "size", header: "Size", cell: (n) => <span className="text-sm text-foreground">{sizeLabel(n.size, n.colour)}</span> },
  { id: "state", header: "State", cell: (n) => <span className="text-sm text-muted-foreground">{n.state === "held" ? "Reserved" : "Freed"}</span> },
  { id: "when", header: "Since", cell: (n) => <span className="text-sm text-muted-foreground">{formatStamp(n.freed_at ?? n.held_at)}</span> },
];

/** The moments the batch moved, oldest first. */
function history(b: BatchDetail): { label: string; at: string }[] {
  const rows: [string, string | null][] = [
    ["Reservations opened", b.opened_at],
    ["Reservations closed", b.closed_at],
    ["Went ahead with the maker", b.went_ahead_at],
    ["Dispatch date moved", b.extended_at],
    ["Arrived", b.arrived_at],
    ["Dispatched", b.dispatched_at],
    ["Called off", b.called_off_at],
  ];
  return rows.filter((r): r is [string, string] => r[1] !== null).map(([label, at]) => ({ label, at })).sort((a, z) => a.at.localeCompare(z.at));
}

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-1">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd>{children}</dd>
    </div>
  );
}

export function BatchDetailSkeleton() {
  return (
    <div className="flex flex-col gap-6" aria-hidden>
      <Skeleton className="h-8 w-72 max-w-full" />
      <div className="grid gap-4 sm:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <Skeleton key={i} className={cn("h-12", skeletonWidth(i))} />
        ))}
      </div>
      <Skeleton className="h-40 w-full" />
    </div>
  );
}

/**
 * One batch: how many are reserved, its dates and dispatch clock, what can be done now (only those buttons show),
 * the sizes and piece numbers, its product's Notify me list, and when it moved.
 */
export function BatchDetailView({ id }: { id: string }) {
  const { can } = useSession();
  const { data: b, isPending, error } = useBatch(id);
  const [acting, setActing] = useState<BatchAction | null>(null);
  const [notice, showNotice] = useTransientMessage(6000);
  if (error) {
    return (
      <p role="alert" className="text-sm text-danger">
        This batch could not load. Please try again.
      </p>
    );
  }
  if (isPending) return <BatchDetailSkeleton />;

  const manage = can("batches.manage");
  const done = (message: string) => {
    setActing(null);
    showNotice(message);
  };
  const steps = history(b);
  const actions = (
    <div className="flex flex-wrap gap-2">
      {manage
        ? b.actions.map((a) => (
            <Button key={a} type="button" variant={a === "call_off" ? "outline" : a === b.actions[0] ? "default" : "outline"} className="h-11 px-3 sm:h-9" onClick={() => setActing(a)}>
              {ACTION_WORDS[a]}
            </Button>
          ))
        : null}
      {can("money.view") && can("costs.view") ? (
        // What the batch's pieces earned once invoiced at packing (13b).
        <Link href={marginHref({ batch: b.id }, "batches")} className={cn(buttonVariants({ variant: "outline" }), "h-11 gap-2 px-3 sm:h-9")}>
          <TrendingUp aria-hidden className="size-4" strokeWidth={1.5} />
          See what it earned
        </Link>
      ) : null}
    </div>
  );

  return (
    <>
      <PageHeader title={`${b.product_name}, ${b.label}`} description={b.taking ? "Taking reservations on the store now." : undefined} action={actions} />
      {notice ? (
        <p role="status" className="mb-4 text-sm text-foreground">
          {notice}
        </p>
      ) : null}
      <div className="flex flex-col gap-6">
        <NewsPart row={b.id} part="reservations">
        <Panel title="Reservations" icon={Bookmark}>
          <dl className="grid gap-5 sm:grid-cols-4">
            <Fact label="State">
              <BatchStateBadge state={b.state} />
            </Fact>
            <Fact label="Reserved">
              <ReservedBar batch={b} />
            </Fact>
            <Fact label="Made once">
              <span className="text-sm text-foreground tabular-nums">{areReserved(b.go_ahead)}</span>
            </Fact>
            <Fact label="Last day of reservations">
              <span className="text-sm text-foreground">{dayLabel(b.closes_on)}</span>
            </Fact>
            <Fact label="Dispatched by">
              <DispatchClock batch={b} />
            </Fact>
            {b.first_dispatch_by ? (
              <Fact label="First promised">
                <span className="text-sm text-muted-foreground">{dayLabel(b.first_dispatch_by)}</span>
              </Fact>
            ) : null}
            {b.maker_name ? (
              <Fact label="Maker">
                <span className="text-sm text-foreground">{b.maker_name}</span>
              </Fact>
            ) : null}
            {b.purchase_order ? (
              <Fact label="Purchase order">
                {b.purchase_order.id ? (
                  <Link href={`/purchase-orders?po=${b.purchase_order.id}`} className="text-sm text-foreground underline underline-offset-4">
                    {b.purchase_order.number}
                  </Link>
                ) : (
                  <span className="text-sm text-foreground">{b.purchase_order.number}</span>
                )}
              </Fact>
            ) : null}
            {b.cost_paise !== null ? (
              <Fact label={b.purchase_order ? "Order value before GST" : "Batch cost"}>
                <span className="text-sm text-foreground tabular-nums">{formatPaise(b.cost_paise)}</span>
              </Fact>
            ) : null}
          </dl>
          {b.purchase_order?.bis ? (
            <div className="mt-4">
              <BISNote bis={b.purchase_order.bis} vendorName={b.purchase_order.vendor_name ?? "The maker"} />
            </div>
          ) : null}
          <p className="mt-5 text-sm text-muted-foreground">
            A piece is reserved, and gets its number, when its payment is confirmed.{" "}
            <Link href={`/products/${b.product_id}`} className="text-foreground underline underline-offset-4">
              Open the product
            </Link>
          </p>
        </Panel>
        </NewsPart>

        {b.state === "planned" || b.state === "open" ? (
          <Panel title="Notify me list" icon={BellRing} description="People who asked to hear when this piece opens.">
            <p className="text-sm text-foreground">
              {b.list_people === 0 ? "Nobody is on the list yet." : `${b.list_people} on the list, ${b.list_untold} not told yet.`}{" "}
              {b.list_people > 0 ? (
                <Link href="/lists" className="underline underline-offset-4">
                  Open Lists to download it and mark it told
                </Link>
              ) : null}
            </p>
          </Panel>
        ) : null}

        {can("orders.view") ? (
          <Suspense fallback={null}>
            <BatchOrders batchId={b.id} />
          </Suspense>
        ) : null}

        <Panel title="Sizes" icon={Ruler}>
          <EntityTable
            label="Sizes in the batch"
            columns={SIZE_COLUMNS}
            rows={b.sizes}
            rowKey={(s) => s.variant_id}
            renderCard={(s) => (
              <div className="flex items-center justify-between gap-3">
                <span className="text-sm text-foreground">{sizeLabel(s.size, s.colour)}</span>
                <span className="text-sm text-foreground tabular-nums">{s.held} reserved</span>
              </div>
            )}
          />
        </Panel>

        <Panel title="Piece numbers" icon={Hash} description="Given out one by one as payments are confirmed. A freed number goes to the next shopper.">
          {b.numbers.length === 0 ? (
            <p className="text-sm text-muted-foreground">No piece is reserved yet.</p>
          ) : (
            <EntityTable
              label="Piece numbers"
              columns={NUMBER_COLUMNS}
              rows={b.numbers}
              rowKey={(n) => `${n.no}-${n.held_at}`}
              renderCard={(n) => (
                <div className="flex items-center justify-between gap-3">
                  <span className="text-sm font-medium text-foreground tabular-nums">{String(n.no).padStart(2, "0")}</span>
                  <span className="text-sm text-muted-foreground">
                    {sizeLabel(n.size, n.colour)}, {n.state === "held" ? "reserved" : "freed"}
                  </span>
                </div>
              )}
            />
          )}
        </Panel>

        {steps.length > 0 || b.notes ? (
          <Panel title="History and notes" icon={History}>
            {steps.length > 0 ? (
              <ol className="grid gap-2">
                {steps.map((s) => (
                  <li key={s.label} className="flex flex-wrap justify-between gap-2 text-sm">
                    <span className="text-foreground">{s.label}</span>
                    <span className="text-muted-foreground">{formatStamp(s.at)}</span>
                  </li>
                ))}
              </ol>
            ) : null}
            {b.notes ? <p className="mt-4 whitespace-pre-line text-sm text-muted-foreground">{b.notes}</p> : null}
          </Panel>
        ) : null}
      </div>

      {acting === "edit" ? (
        <BatchPlanDialog productId={b.product_id} productName={b.product_name} batch={b} onClose={() => setActing(null)} onSaved={() => done(`${b.label} saved.`)} />
      ) : acting ? (
        <BatchActionDialog batch={b} action={acting} onClose={() => setActing(null)} onDone={done} />
      ) : null}
    </>
  );
}

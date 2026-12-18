"use client";

import { ClipboardList, PackageMinus, Plus } from "lucide-react";
import { memo, useCallback, useEffect, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { dayLabel } from "@/components/shared/date-field";
import { DebouncedSearch } from "@/components/shared/debounced-search";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination } from "@/components/shared/pagination";
import { PxSelect } from "@/components/shared/px-select";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { MarkAllSeen, RowDot } from "@/features/news/components/news-bits";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { PO_STATES, type PO, type PORow, usePurchaseOrder, usePurchaseOrders } from "../api/purchase-orders";
import { type Draft, PO_STATE_WORDS, POSheet } from "./po-sheet";
import { RunningLowView } from "./running-low-view";

// Running low (12c) sits beside the orders, for everyone who sees purchase orders.
const VIEWS = [
  { value: "orders", label: "Orders", icon: ClipboardList },
  { value: "low", label: "Running low", icon: PackageMinus },
] as const;

const STATE_ITEMS = [{ value: "", label: "Every state" }, ...PO_STATES.map((s) => ({ value: s, label: PO_STATE_WORDS[s] }))];

function StateBadge({ r }: { r: Pick<PORow, "state" | "late"> }) {
  return (
    <span className="inline-flex flex-wrap gap-1">
      <Badge variant={r.state === "ordered" ? "default" : r.state === "draft" ? "secondary" : "outline"}>{PO_STATE_WORDS[r.state]}</Badge>
      {r.late ? <Badge variant="destructive">Late</Badge> : null}
    </span>
  );
}

function columnsFor(amounts: boolean): Column<PORow>[] {
  const cols: Column<PORow>[] = [
    {
      id: "number",
      header: "Order",
      cell: (r) => (
        <span className="inline-flex items-center gap-2 text-sm text-foreground tabular-nums">
          {r.number}
          <RowDot tab="/purchase-orders" row={r.id} />
        </span>
      ),
    },
    {
      id: "vendor",
      header: "Vendor",
      cell: (r) => (
        <span className="grid">
          <span className="text-sm text-foreground">{r.vendor_name}</span>
          {r.batch_label ? <span className="text-xs text-muted-foreground">{r.batch_label}</span> : null}
        </span>
      ),
    },
    { id: "ready", header: "Ready by", cell: (r) => <span className="text-sm tabular-nums">{r.expected_on ? dayLabel(r.expected_on) : "Not given"}</span> },
    { id: "pieces", header: "Pieces", className: "text-right", cell: (r) => <span className="text-sm tabular-nums">{r.pieces}</span> },
  ];
  if (amounts) cols.push({ id: "value", header: "Value", className: "text-right", cell: (r) => <span className="text-sm tabular-nums">{formatPaise(r.value_paise ?? 0)}</span> });
  cols.push({ id: "state", header: "State", cell: (r) => <StateBadge r={r} /> });
  return cols;
}

/** A PO on a phone: the whole card opens it. */
const POCard = memo(function POCard({ row, onOpen }: { row: PORow; onOpen: (id: string) => void }) {
  return (
    <button type="button" onClick={() => onOpen(row.id)} className="grid w-full gap-1 text-left">
      <span className="flex items-baseline justify-between gap-3">
        <span className="inline-flex min-w-0 items-center gap-2 text-sm text-foreground">
          <span className="tabular-nums">{row.number}</span>
          <span className="truncate">{row.vendor_name}</span>
          <RowDot tab="/purchase-orders" row={row.id} />
        </span>
        {row.value_paise !== null ? <span className="text-sm tabular-nums">{formatPaise(row.value_paise)}</span> : null}
      </span>
      <span className="text-xs text-muted-foreground">
        {[row.batch_label, `${row.pieces} pieces`, row.expected_on ? `ready by ${dayLabel(row.expected_on)}` : ""].filter(Boolean).join(", ")}
      </span>
      <StateBadge r={row} />
    </button>
  );
});

/** The page while it loads, in the shape it will have. */
export function PurchaseOrdersSkeleton() {
  return (
    <div aria-busy aria-label="Loading purchase orders" className="border border-border">
      <EntityTableSkeleton columns={6} />
    </div>
  );
}

function OpeningSheet({ onClose }: { onClose: () => void }) {
  return (
    <DetailSheet open onOpenChange={(o) => !o && onClose()} title="Opening the purchase order">
      <div aria-busy aria-label="Loading the purchase order" className="grid gap-5 p-4 sm:p-5">
        {[0, 1, 2, 3].map((i) => (
          <div key={i} className="grid gap-2">
            <Skeleton className="h-3 w-24" />
            <Skeleton className={cn("h-9", skeletonWidth(i))} />
          </div>
        ))}
      </div>
    </DetailSheet>
  );
}

/** A PO opened from the list, a link, the search bar or a batch, read in full. */
function OpenPO({ id, onClose, onDone }: { id: string; onClose: () => void; onDone: (po: PO, said: string) => void }) {
  const p = usePurchaseOrder(id);
  // A failed refresh of an open PO keeps the sheet (and what is typed); only a PO that never loaded says so here.
  if (p.error && !p.data) {
    return (
      <p role="alert" className="mt-4 flex flex-wrap items-center gap-x-3 text-sm text-danger">
        {errorMessage(p.error)}
        <Button type="button" variant="link" className="h-11 px-0 sm:h-9" onClick={onClose}>
          Back to the purchase orders
        </Button>
      </p>
    );
  }
  if (!p.data) return <OpeningSheet onClose={onClose} />;
  return <POSheet key={p.data.id} po={p.data} onClose={onClose} onDone={onDone} />;
}

/**
 * Purchase orders (Phase 12a): orders to makers for pieces of some sizes, by the day they will be ready. Owners, admins
 * and finance make, order and cancel them; operations read them without prices. The state, the search, the page and
 * the open PO live in the address.
 */
export function PurchaseOrdersView() {
  const { can } = useSession();
  const mayMake = can("purchases.manage");
  const { params, page, size, go } = useListParams();
  const q = params.get("q") ?? "";
  const asked = params.get("state") ?? "";
  const state = PO_STATES.some((s) => s === asked) ? asked : "";
  const open = params.get("po");
  const view = params.get("view") === "low" ? "low" : "orders";
  const list = usePurchaseOrders({ state, q, page, size }, view === "orders");
  const [making, setMaking] = useState(0);
  // What a new PO starts with: empty from New purchase order, filled from Order more on Running low.
  const [start, setStart] = useState<Draft | undefined>(undefined);
  const [notice, showNotice] = useTransientMessage(6000);
  const setOpen = useCallback((id: string | null) => go({ po: id ?? "" }), [go]);
  const data = list.data;
  const pastEnd = data !== undefined && !list.isPlaceholderData && data.items.length === 0 && data.total > 0 && page > 1;
  useEffect(() => {
    if (pastEnd) go({ page: "" });
  }, [pastEnd, go]);
  const done = (po: PO, said: string) => {
    showNotice(said);
    setMaking(0);
    setOpen(po.id);
  };
  const filtered = Boolean(q || state);

  return (
    <>
      <PageHeader
        title="Purchase orders"
        description="Orders to makers: which sizes, how many and by when. A draft changes freely; once ordered its sizes are fixed."
        action={
          <div className="flex flex-wrap items-center gap-2">
            <MarkAllSeen tab="/purchase-orders" />
            {mayMake ? (
              <Button type="button" className="h-11 gap-2 sm:h-9" onClick={() => { setOpen(null); setStart(undefined); setMaking((n) => n + 1); }}>
                <Plus aria-hidden strokeWidth={1.5} />
                New purchase order
              </Button>
            ) : (
              <p className="max-w-56 text-xs text-muted-foreground">Owners, admins and finance make purchase orders.</p>
            )}
          </div>
        }
      />
      <p role="status" aria-live="polite" className={notice ? "mb-4 border border-border bg-surface px-4 py-2 text-sm" : "sr-only"}>
        {notice}
      </p>
      <ChoiceToggle label="Show" options={VIEWS} value={view} onChange={(v) => go({ view: v === "orders" ? "" : v, page: "" })} className="mb-4 max-w-md" />
      {view === "low" ? (
        <RunningLowView
          onOrderMore={(d) => {
            setOpen(null);
            setStart(d);
            setMaking((n) => n + 1);
          }}
        />
      ) : (
        <>
          <div className="mb-4 grid gap-3 md:grid-cols-[minmax(0,1fr)_14rem] md:items-end">
            <DebouncedSearch value={q} onCommit={(v) => go({ q: v, page: "" })} label="Search purchase orders" placeholder="PO number, vendor or product" className="min-w-0" />
            <PxSelect label="State" value={state} onChange={(v) => go({ state: v, page: "" })} items={STATE_ITEMS} className="h-11 sm:h-9" />
          </div>
          {list.isPending || pastEnd ? (
            <PurchaseOrdersSkeleton />
          ) : list.error ? (
            <LoadFailed icon={ClipboardList} title="The purchase orders did not load" error={list.error} onRetry={() => void list.refetch()} />
          ) : list.data.items.length === 0 ? (
            <div className="border border-border">
              <EmptyState
                icon={ClipboardList}
                title={filtered ? "No purchase order matches" : "No purchase orders yet"}
                text={filtered ? "Try other words, or every state." : mayMake ? "Make the first with New purchase order." : "Purchase orders appear here once an owner, admin or finance makes one."}
                action={
                  filtered ? (
                    <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => go({ q: "", state: "", page: "" })}>
                      Show every purchase order
                    </Button>
                  ) : mayMake ? (
                    <Button className="h-11 gap-2 px-4 sm:h-9" onClick={() => { setOpen(null); setStart(undefined); setMaking((n) => n + 1); }}>
                      <Plus aria-hidden strokeWidth={1.5} />
                      New purchase order
                    </Button>
                  ) : undefined
                }
              />
            </div>
          ) : (
            <div className={cn("transition-opacity duration-150", list.isPlaceholderData && "opacity-60")}>
              <EntityTable label="Purchase orders" columns={columnsFor(list.data.amounts)} rows={list.data.items} rowKey={(r) => r.id} onRowClick={(r) => setOpen(r.id)} renderCard={(r) => <POCard row={r} onOpen={setOpen} />} />
              <Pagination page={page} size={size} total={list.data.total} onPageChange={(p) => go({ page: String(p) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
            </div>
          )}
        </>
      )}
      {open ? <OpenPO id={open} onClose={() => setOpen(null)} onDone={done} /> : null}
      {making > 0 && !open ? <POSheet key={`new-${making}`} po={null} start={start} onClose={() => setMaking(0)} onDone={done} /> : null}
    </>
  );
}

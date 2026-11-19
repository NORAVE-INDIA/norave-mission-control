"use client";

import Link from "next/link";
import { useState } from "react";

import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { Pagination } from "@/components/shared/pagination";
import { Panel } from "@/components/shared/panel";
import { errorMessage } from "@/lib/api/client";
import { formatDateIst } from "@/lib/format";
import { formatPaise } from "@/lib/money";

import { useBatchOrders } from "../api/hooks";
import type { OrderRow } from "../api/schemas";
import { piecesText } from "../lib/orders";
import { OrderStatus, TestMark } from "./order-parts";

function OrderLink({ order }: { order: OrderRow }) {
  return (
    <span className="flex items-center gap-2">
      <Link href={`/orders?open=${order.id}`} className="font-medium text-foreground tabular-nums underline-offset-4 hover:underline">
        {order.number}
      </Link>
      {order.is_test ? <TestMark /> : null}
    </span>
  );
}

const COLUMNS: Column<OrderRow>[] = [
  { id: "number", header: "Order", cell: (o) => <OrderLink order={o} /> },
  { id: "shopper", header: "Shopper", className: "max-w-[14rem]", cell: (o) => <span className="block truncate text-sm">{o.shopper || o.email}</span> },
  { id: "pieces", header: "Pieces", cell: (o) => <span className="text-sm tabular-nums">{piecesText(o.piece_nos) || `${o.pieces}`}</span> },
  { id: "total", header: "Total", cell: (o) => <span className="text-sm tabular-nums">{formatPaise(o.total_paise)}</span> },
  { id: "status", header: "Status", cell: (o) => <OrderStatus status={o.status} /> },
];

/** The paid and later orders holding pieces of one batch, paged on the server since a batch can take many orders. */
export function BatchOrders({ batchId }: { batchId: string }) {
  // shortcut: the page lives in this panel, not the address, since the batch page has no other list; move it to the address if one is added.
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(20);
  const orders = useBatchOrders(batchId, page, size);
  // Past the last page (the list shrank): back to the first page instead of saying there are none.
  const pastEnd = Boolean(orders.data) && !orders.isPlaceholderData && orders.data?.items.length === 0 && page > 1;
  // Set while rendering, React's way to adjust state from what just came back, so no effect runs a second render.
  if (pastEnd) setPage(1);

  return (
    <Panel title="Orders" description="Orders holding pieces of this batch, newest first." className="[&>div]:p-0">
      {orders.isPending || pastEnd ? (
        <EntityTableSkeleton columns={COLUMNS.length} rows={3} />
      ) : orders.error ? (
        <p role="alert" className="p-4 text-sm text-danger">{errorMessage(orders.error)}</p>
      ) : orders.data.total === 0 ? (
        <p className="p-4 text-sm text-muted-foreground">No paid order holds a piece of this batch yet.</p>
      ) : (
        <>
          <EntityTable
            label="Orders of this batch"
            columns={COLUMNS}
            rows={orders.data.items}
            rowKey={(o) => o.id}
            renderCard={(o) => (
              <div className="grid gap-1">
                <span className="flex items-center justify-between gap-2">
                  <OrderLink order={o} />
                  <OrderStatus status={o.status} />
                </span>
                <span className="text-xs text-muted-foreground">
                  {[o.shopper || o.email, piecesText(o.piece_nos), formatPaise(o.total_paise), formatDateIst(new Date(o.created_at))].filter(Boolean).join(", ")}
                </span>
              </div>
            )}
          />
          <Pagination page={page} size={size} total={orders.data.total} onPageChange={setPage} onSizeChange={(n) => { setSize(n); setPage(1); }} />
        </>
      )}
    </Panel>
  );
}

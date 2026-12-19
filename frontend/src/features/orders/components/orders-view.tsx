"use client";

import { AlarmClock, Ban, CalendarClock, CircleCheck, Hourglass, Pause, ShoppingBag, Truck, Undo2, type LucideIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { Checkbox } from "@/components/ui/checkbox";
import { DebouncedSearch } from "@/components/shared/debounced-search";
import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { Button } from "@/components/ui/button";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { MarkAllSeen, NewsElsewhere, RowDot } from "@/features/news/components/news-bits";
import { Pagination } from "@/components/shared/pagination";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { formatClock, formatDateIst, formatDay } from "@/lib/format";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { useOrderCounts, useOrders } from "../api/hooks";
import type { OrderRow, PackManyResult } from "../api/schemas";
import { REFUNDS_LIST, isLate, ordersQuery, paymentText, returnRowText } from "../lib/orders";
import { OrderSheet } from "./order-sheet";
import { GiftMark, OrderStatus, PaymentMark, ShopperText, TestMark } from "./order-parts";
import { OrderTabs } from "./order-tabs";
import { OrdersExport } from "./orders-export";
import { BookOutcome, BookTogether, type Booked } from "./book-together";
import { ChosenBar, PackChosen, PackOutcome, PackTogether, ShipChosen } from "./pack-together";
import { HandoverButton, TrackingBack } from "./tracking-back";
import { ReturnScan } from "./return-scan";

const NONE: Map<string, OrderRow> = new Map();

/** The tick box of a row in To pack (13b-4), for choosing orders to pack together. */
function ChooseBox({ order, chosen, onChange }: { order: OrderRow; chosen: boolean; onChange: (on: boolean) => void }) {
  return (
    // The row opens its order; the tick box only chooses it.
    <span className="flex min-h-11 items-center" onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()} role="presentation">
      <Checkbox aria-label={`Choose ${order.number}`} checked={chosen} onCheckedChange={(v) => onChange(v === true)} />
    </span>
  );
}

function NumberCell({ order }: { order: OrderRow }) {
  return (
    <span className="flex items-center gap-2">
      <span className="font-medium whitespace-nowrap text-foreground tabular-nums">{order.number}</span>
      {order.is_test ? <TestMark /> : null}
      {order.gift ? <GiftMark /> : null}
      <RowDot tab="/orders" row={order.id} />
    </span>
  );
}

function Shopper({ order }: { order: OrderRow }) {
  return (
    <span className="grid min-w-0">
      <ShopperText order={order} />
      {order.shopper && order.email ? <span className="truncate text-xs text-muted-foreground">{order.email}</span> : null}
    </span>
  );
}

function Placed({ order }: { order: OrderRow }) {
  const d = new Date(order.created_at);
  return (
    <span className="grid">
      <span className="text-sm whitespace-nowrap tabular-nums">{formatClock(d)}</span>
      <span className="text-xs whitespace-nowrap text-muted-foreground">{formatDateIst(d)}</span>
    </span>
  );
}

/** What comes next for the order: when it should leave us (late in red, or waiting for its batch), where it is on the
 * road, or the day it arrived. */
/** One line of what happens next, with its icon (E10b). */
function NextLine({ icon: Icon, className, children }: { icon: LucideIcon; className?: string; children: React.ReactNode }) {
  return (
    <span className={cn("inline-flex items-start gap-1.5 text-sm", className)}>
      <Icon aria-hidden className="mt-0.5 size-4 shrink-0" strokeWidth={1.5} />
      {children}
    </span>
  );
}

function Next({ order }: { order: OrderRow }) {
  if (order.status === "paid" || order.status === "packed") {
    if (order.cancel_requested_at) return <NextLine icon={Ban} className="text-danger">Asked to cancel</NextLine>;
    if (order.hold_reason) return <NextLine icon={Pause} className="text-danger">On hold</NextLine>;
    if (order.waiting) return <NextLine icon={Hourglass} className="text-muted-foreground">Waiting for Batch {String(order.waiting_batch).padStart(2, "0")}</NextLine>;
    if (!order.leave_by) return null;
    const late = isLate(order.leave_by);
    return (
      <NextLine icon={late ? AlarmClock : CalendarClock} className={late ? "text-danger" : undefined}>
        {late ? "Late, was due " : "Leaves by "}
        {formatDay(order.leave_by)}
      </NextLine>
    );
  }
  if (order.status === "shipped") {
    return (
      <span className="grid">
        <NextLine icon={Truck}>{order.courier}</NextLine>
        <span className="font-mono text-xs text-muted-foreground">{order.tracking}</span>
        {/* Long on the road (13b-3a): days since it left us, red once past the line in Sales, Delivery; or back with us (13b-3c). */}
        {order.came_back ? (
          <span className="text-xs text-danger">Came back to us</span>
        ) : (
          <span className={order.long_on_road ? "text-xs text-danger" : "text-xs text-muted-foreground"}>{roadText(order.road_days)}</span>
        )}
      </span>
    );
  }
  if (order.return_state) {
    return (
      <NextLine icon={Undo2} className={order.return_state === "asked" ? "text-danger" : undefined}>
        {returnRowText(order.return_state, order.return_exchange)}
      </NextLine>
    );
  }
  if (order.status === "delivered" && order.delivered_at) return <NextLine icon={CircleCheck}>Delivered {formatDateIst(new Date(order.delivered_at))}</NextLine>;
  return null;
}

function roadText(days: number): string {
  if (days <= 0) return "Left us today";
  return days === 1 ? "On the road 1 day" : `On the road ${days} days`;
}

function piecesWord(n: number): string {
  return n === 1 ? "1 piece" : `${n} pieces`;
}

const COLUMNS = 7;

/** The Orders page: every order placed on the store, newest first, searched by number, name or email and filtered by
 * status. An order opens in a side panel with its lines, address, payments and timeline. */
export function OrdersView() {
  const { params, page, size, go } = useListParams();
  // Roles without the shopper's details search by order number only, the server matches nothing else for them.
  const session = useSession();
  const contact = session.can("orders.view_contact");
  const q = params.get("q") ?? "";
  const status = params.get("status") ?? "";
  const orders = useOrders(ordersQuery({ q, status, page, size }));
  const counts = useOrderCounts().data;
  // An order can be opened from the address (a link from a batch), then from a click.
  const [clicked, setOpen] = useState<string | null>(null);
  // An empty ?open= (an old or hand made link) opens nothing, never an empty panel.
  const urlOpen = params.get("open") || null;
  // A link to another order from inside the panel (an exchange order and its first order, 5b5) opens that one.
  const [seenOpen, setSeenOpen] = useState(urlOpen);
  if (seenOpen !== urlOpen) {
    setSeenOpen(urlOpen);
    setOpen(null);
  }
  const open = clicked ?? urlOpen;
  // Batch day (13b-4): orders chosen in To pack (to pack together) or Packed (Shiprocket's file, papers again), by id
  // with the row as seen, for the people who pack. Changing list starts the choice again.
  // On its way (13b-4d): the chosen ones' courier handover list, printed again.
  const choosing = (status === "paid" || status === "packed" || status === "shipped") && session.can("orders.fulfil");
  // The choice belongs to the list it was made on: on another list it is gone, never mixed with a new one.
  const [choice, setChoice] = useState<{ list: string; rows: Map<string, OrderRow> }>(() => ({ list: status, rows: new Map() }));
  const chosen = choice.list === status ? choice.rows : NONE;
  const setChosen = (next: (cur: Map<string, OrderRow>) => Map<string, OrderRow>) => setChoice((cur) => ({ list: status, rows: next(cur.list === status ? cur.rows : new Map()) }));
  const [packing, setPacking] = useState(false);
  const [outcome, setOutcome] = useState<{ results: PackManyResult[]; orders: OrderRow[] } | null>(null);
  const [booking, setBooking] = useState(false);
  const [booked, setBooked] = useState<Booked | null>(null);
  const choose = (o: OrderRow, on: boolean) =>
    setChosen((cur) => {
      const next = new Map(cur);
      if (on) next.set(o.id, o);
      else next.delete(o.id);
      return next;
    });
  // Off To pack (or for someone who cannot pack) nothing counts as chosen, so nothing chosen there is packed from another list.
  const picked = choosing ? chosen : NONE;

  // Built each render: the tick box knows the list open now (a few rows, nothing heavy).
  const columns: Column<OrderRow>[] = [
      ...(choosing ? [{ id: "choose", header: "Choose", className: "w-px", cell: (o: OrderRow) => <ChooseBox order={o} chosen={picked.has(o.id)} onChange={(on) => choose(o, on)} /> }] : []),
      { id: "number", header: "Order", cell: (o) => <NumberCell order={o} /> },
      { id: "placed", header: "Placed", cell: (o) => <Placed order={o} /> },
      { id: "shopper", header: "Shopper", className: "max-w-[16rem]", cell: (o) => <Shopper order={o} /> },
      { id: "total", header: "Total", cell: (o) => <span className="grid"><span className="text-sm tabular-nums">{formatPaise(o.total_paise)}</span><span className="text-xs text-muted-foreground">{piecesWord(o.pieces)}</span></span> },
      { id: "status", header: "Status", cell: (o) => <OrderStatus status={o.status} /> },
      { id: "next", header: "Next", cell: (o) => <Next order={o} /> },
      { id: "payment", header: "Payment", cell: (o) => <PaymentMark status={o.pay_status} method={o.pay_method} /> },
  ];
  const filtered = Boolean(q || status);
  // Past the last page (an old bookmark): the server sends no rows and no total there, so go back to the first page
  // instead of saying there are no orders.
  const pastEnd = Boolean(orders.data) && !orders.isPlaceholderData && orders.data?.items.length === 0 && page > 1;
  useEffect(() => {
    if (pastEnd) go({ page: "" });
  }, [pastEnd, go]);

  return (
    <>
      <PageHeader title="Orders" description="Every order placed on the store, newest first. Open an order to see what was bought, where it goes and how it was paid." action={<span className="flex flex-wrap items-center gap-2"><MarkAllSeen tab="/orders" /><OrdersExport /></span>} />
      <div className="mb-4 grid min-w-0 gap-3">
        <DebouncedSearch label={contact ? "Search by order number, tracking number, name or email" : "Search by order number or tracking number"} placeholder={contact ? "Order, tracking, name or email" : "Order or tracking number"} value={q} onCommit={(v) => go({ q: v, page: "" })} className="w-full sm:w-72" />
        <OrderTabs value={status} counts={counts} onChange={(v) => go({ status: v, page: "" })} />
      </div>
      {orders.data ? <NewsElsewhere tab="/orders" shown={orders.data.items.map((o) => o.id)} onOpen={setOpen} /> : null}
      {outcome ? <PackOutcome results={outcome.results} orders={outcome.orders} onOpen={setOpen} onClose={() => setOutcome(null)} /> : null}
      {booked ? <BookOutcome out={booked} onOpen={setOpen} onClose={() => setBooked(null)} /> : null}
      {status === REFUNDS_LIST ? <p className="mb-3 text-sm text-muted-foreground">Orders refunded in the last 7 days, test orders left out. Choose All to see every order.</p> : null}
      {(status === "paid" || status === "packed") && !choosing ? <p className="mb-3 text-sm text-muted-foreground">Only owners, admins and operations pack and dispatch orders.</p> : null}
      {status === "shipped" && !choosing ? <p className="mb-3 text-sm text-muted-foreground">Only owners, admins and operations print the courier handover list.</p> : null}
      {status === "packed" && choosing ? <TrackingBack /> : null}
      {status === "returns" ? (
        session.can("orders.fulfil") ? (
          <ReturnScan onOpen={setOpen} />
        ) : (
          <p className="mb-3 text-sm text-muted-foreground">Only owners, admins and operations check a returned piece.</p>
        )
      ) : null}
      {choosing && picked.size > 0 ? (
        <ChosenBar
          count={picked.size}
          onAll={() => setChosen((cur) => new Map([...cur, ...(orders.data?.items ?? []).map((o) => [o.id, o] as const)]))}
          onClear={() => setChosen(() => new Map())}
        >
          {status === "paid" ? (
            <PackChosen onPack={() => setPacking(true)} />
          ) : status === "packed" ? (
            <ShipChosen ids={[...picked.keys()]} canContact={contact} onBook={() => setBooking(true)} />
          ) : (
            <div className="flex justify-end">
              <HandoverButton ids={[...picked.keys()]} />
            </div>
          )}
        </ChosenBar>
      ) : null}
      {orders.isPending || pastEnd ? (
        <div className="border border-border">
          <EntityTableSkeleton columns={COLUMNS} wide />
        </div>
      ) : orders.error ? (
        <div className="border border-border">
          <LoadFailed icon={ShoppingBag} title="The orders did not load" error={orders.error} onRetry={() => void orders.refetch()} />
        </div>
      ) : orders.data.items.length === 0 ? (
        <div className="border border-border">
          <EmptyState icon={ShoppingBag} title={filtered ? "No orders match" : "No orders yet"} text={filtered ? (contact ? "Try another number, name or status." : "Try another order number or status.") : "Orders appear here as soon as a shopper presses Pay on the store."} action={filtered ? <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => go({ q: "", status: "", page: "" })}>Show every order</Button> : undefined} />
        </div>
      ) : (
        <div className="border border-border">
          <EntityTable
            wide
            label="Orders"
            columns={columns}
            rows={orders.data.items}
            rowKey={(o) => o.id}
            onRowClick={(o) => setOpen(o.id)}
            renderCard={(o) => (
              <span className="flex items-start gap-3">
              {choosing ? <ChooseBox order={o} chosen={picked.has(o.id)} onChange={(on) => choose(o, on)} /> : null}
              <button type="button" onClick={() => setOpen(o.id)} className="grid w-full gap-1.5 text-left">
                <span className="flex items-center justify-between gap-2">
                  <NumberCell order={o} />
                  <OrderStatus status={o.status} />
                </span>
                <Shopper order={o} />
                <span className="text-xs text-muted-foreground">
                  {[formatPaise(o.total_paise), piecesWord(o.pieces), paymentText(o.pay_status, o.pay_method), formatDateIst(new Date(o.created_at))].join(", ")}
                </span>
                <Next order={o} />
              </button>
              </span>
            )}
          />
          <Pagination page={page} size={size} total={orders.data.total} onPageChange={(n) => go({ page: String(n) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
        </div>
      )}
      {packing ? (
        <PackTogether
          orders={[...picked.values()]}
          onClose={() => setPacking(false)}
          onDone={(results) => {
            setOutcome({ results, orders: [...picked.values()] });
            setChosen(() => new Map());
            setPacking(false);
          }}
        />
      ) : null}
      {booking ? (
        <BookTogether
          orders={[...picked.values()]}
          onClose={() => setBooking(false)}
          onDone={(out) => {
            setBooked(out);
            setChosen(() => new Map());
            setBooking(false);
          }}
        />
      ) : null}
      <OrderSheet id={open} onClose={() => { setOpen(null); if (params.get("open")) go({ open: "" }); }} />
    </>
  );
}

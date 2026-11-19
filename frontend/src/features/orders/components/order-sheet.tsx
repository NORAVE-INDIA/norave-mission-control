"use client";

import { DetailSheet } from "@/components/shared/detail-sheet";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { Fact } from "@/features/people/components/fact";
import { errorMessage } from "@/lib/api/client";
import { formatDateIst, formatDateTime } from "@/lib/format";
import { formatPaise } from "@/lib/money";

import { useOrder } from "../api/hooks";
import type { Address, Line, OrderEvent, Payment, Refund } from "../api/schemas";
import { engineText, methodText, piecesText, statusText } from "../lib/orders";
import { OrderStatus, TestMark } from "./order-parts";

/** "12 Dec 2026" from a "2026-12-12" day, read in IST. */
function dayText(day: string): string {
  return day ? formatDateIst(new Date(`${day}T00:00:00+05:30`)) : "";
}

function Part({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="border-b border-border p-4 last:border-b-0 sm:p-5">
      <h3 className="mb-2 text-sm font-medium text-foreground">{title}</h3>
      {children}
    </section>
  );
}

function LineRow({ line }: { line: Line }) {
  const what = [line.size, line.colour].filter(Boolean).join(", ");
  const batch = line.batch_number ? [`Batch ${String(line.batch_number).padStart(2, "0")}`, piecesText(line.piece_nos), line.dispatch_by ? `leaves by ${dayText(line.dispatch_by)}` : ""].filter(Boolean).join(", ") : "";
  return (
    <li className="flex items-start justify-between gap-4 border-b border-border py-2.5 last:border-b-0">
      <span className="grid min-w-0 gap-0.5">
        <span className="text-sm text-foreground">{line.product_name}</span>
        <span className="text-xs text-muted-foreground">{[what, `${line.quantity} × ${formatPaise(line.unit_price_paise)}`].filter(Boolean).join(", ")}</span>
        {batch ? <span className="text-xs text-muted-foreground">{batch}</span> : null}
      </span>
      <span className="text-sm tabular-nums">{formatPaise(line.line_total_paise)}</span>
    </li>
  );
}

function AddressPart({ address }: { address: Address }) {
  const lines = [address.line1, address.line2, address.landmark, [address.city, address.state, address.pincode].filter(Boolean).join(", ")].filter(Boolean);
  return (
    <dl className="grid grid-cols-2 gap-x-4 gap-y-4">
      <div className="col-span-2 grid gap-0.5">
        <dt className="tracking-label text-[0.65rem] uppercase text-muted-foreground">Deliver to</dt>
        <dd className="text-sm text-foreground">
          {address.name}
          {lines.map((l) => (
            <span key={l} className="block text-muted-foreground">{l}</span>
          ))}
        </dd>
      </div>
      {address.phone ? <Fact label="Mobile number" value={address.phone} /> : null}
      {address.gstin ? <Fact label="GSTIN" value={address.gstin} /> : null}
      {address.note ? <div className="col-span-2"><Fact label="Note for delivery" value={address.note} /></div> : null}
    </dl>
  );
}

function PaymentRow({ payment }: { payment: Payment }) {
  const how = payment.status === "captured" ? `Paid${payment.method ? ` by ${methodText(payment.method)}` : ""}` : payment.status === "failed" ? "Failed" : "Started, not paid";
  return (
    <li className="grid gap-0.5 border-b border-border py-2.5 last:border-b-0">
      <span className="flex justify-between gap-4 text-sm">
        <span className="text-foreground">{how}</span>
        <span className="tabular-nums">{formatPaise(payment.amount_paise)}</span>
      </span>
      <span className="text-xs text-muted-foreground">{[engineText(payment.engine, payment.mode), formatDateTime(new Date(payment.captured_at ?? payment.created_at))].join(", ")}</span>
      {payment.failure_reason ? <span className="text-xs text-danger">{payment.failure_reason}</span> : null}
      <span className="text-xs break-all text-muted-foreground">{[payment.provider_payment_id, payment.provider_order_id].filter(Boolean).join(", ")}</span>
    </li>
  );
}

const REFUND_WORDS: Record<string, string> = { pending: "Refund asked", processed: "Refunded", failed: "Refund failed" };

function RefundRow({ refund }: { refund: Refund }) {
  return (
    <li className="grid gap-0.5 border-b border-border py-2.5 last:border-b-0">
      <span className="flex justify-between gap-4 text-sm">
        <span className={refund.status === "failed" ? "text-danger" : "text-foreground"}>{REFUND_WORDS[refund.status] ?? refund.status}</span>
        <span className="tabular-nums">{formatPaise(refund.amount_paise)}</span>
      </span>
      <span className="text-xs text-muted-foreground">{[refund.reason, `by ${refund.by}`, formatDateTime(new Date(refund.updated_at))].join(", ")}</span>
    </li>
  );
}

function EventRow({ event }: { event: OrderEvent }) {
  return (
    <li className="grid gap-0.5 border-b border-border py-2.5 last:border-b-0">
      <span className="text-sm text-foreground">{event.from ? `${statusText(event.from)} to ${statusText(event.to).toLowerCase()}` : statusText(event.to)}</span>
      <span className="text-xs text-muted-foreground">{[`by ${event.by}`, formatDateTime(new Date(event.at)), event.note].filter(Boolean).join(", ")}</span>
    </li>
  );
}

const W = [55, 70, 48, 65, 58, 72];

export function OrderSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="grid gap-5 p-4 sm:p-5">
      {W.map((_, i) => (
        <div key={i} className="flex justify-between gap-4">
          <Skeleton className={`h-4 ${skeletonWidth(i)}`} />
          <Skeleton className="h-4 w-14" />
        </div>
      ))}
    </div>
  );
}

/** One order: what was bought, where it goes, how it was paid and what happened to it. */
export function OrderSheet({ id, onClose }: { id: string | null; onClose: () => void }) {
  const { can } = useSession();
  const order = useOrder(id);
  const o = order.data;

  return (
    <DetailSheet open={id !== null} onOpenChange={(v) => !v && onClose()} title={o ? o.number : "Order"} description={o ? `Placed ${formatDateTime(new Date(o.created_at))}` : undefined}>
      {o ? (
        <>
          <div className="flex flex-wrap items-center gap-2 border-b border-border p-4 sm:p-5">
            <OrderStatus status={o.status} />
            {o.is_test ? <TestMark /> : null}
            <span className="text-sm text-muted-foreground">{[o.shopper, o.email].filter(Boolean).join(", ")}</span>
          </div>
          <Part title="What was bought">
            <ul aria-label="Pieces in this order">
              {o.lines.map((l) => (
                <LineRow key={l.id} line={l} />
              ))}
            </ul>
            <dl className="mt-2 grid gap-1 text-sm">
              <div className="flex justify-between"><dt className="text-muted-foreground">Delivery</dt><dd>{o.shipping_paise ? formatPaise(o.shipping_paise) : "Free"}</dd></div>
              {o.discount_paise ? <div className="flex justify-between"><dt className="text-muted-foreground">Discount</dt><dd className="tabular-nums">{formatPaise(o.discount_paise)}</dd></div> : null}
              <div className="flex justify-between font-medium"><dt>Total</dt><dd className="tabular-nums">{formatPaise(o.total_paise)}</dd></div>
            </dl>
          </Part>
          <Part title="Delivery">
            {o.address ? (
              <AddressPart address={o.address} />
            ) : (
              <p className="text-sm text-muted-foreground">{can("orders.view_contact") ? "No address on this order yet." : "Only owners, admins, operations and finance see the address and phone."}</p>
            )}
          </Part>
          <Part title="Payment">
            {o.payments.length === 0 ? (
              <p className="text-sm text-muted-foreground">No payment was started.</p>
            ) : (
              <ul aria-label="Payments of this order">
                {o.payments.map((p) => (
                  <PaymentRow key={p.id} payment={p} />
                ))}
              </ul>
            )}
          </Part>
          {o.refunds.length > 0 || o.cancel_reason ? (
            <Part title="Cancel and refund">
              {o.cancel_reason ? <p className="mb-2 text-sm text-foreground">Cancelled{o.cancelled_at ? ` ${formatDateTime(new Date(o.cancelled_at))}` : ""}: {o.cancel_reason}</p> : null}
              <ul aria-label="Refunds of this order">
                {o.refunds.map((r) => (
                  <RefundRow key={r.id} refund={r} />
                ))}
              </ul>
            </Part>
          ) : null}
          <Part title="Timeline">
            {o.timeline.length === 0 ? (
              <p className="text-sm text-muted-foreground">Placed, waiting for payment.</p>
            ) : (
              <ul aria-label="What happened to this order">
                {o.timeline.map((e, i) => (
                  <EventRow key={`${e.at}-${i}`} event={e} />
                ))}
              </ul>
            )}
          </Part>
        </>
      ) : order.error ? (
        <p role="alert" className="p-4 text-sm text-danger sm:p-5">{errorMessage(order.error)}</p>
      ) : (
        <OrderSkeleton />
      )}
    </DetailSheet>
  );
}

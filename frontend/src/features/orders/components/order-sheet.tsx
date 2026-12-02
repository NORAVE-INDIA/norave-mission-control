"use client";

import { useState } from "react";
import {
  History,
  IndianRupee,
  Mail,
  MapPin,
  RotateCcw,
  ShoppingBag,
  type LucideIcon,
} from "lucide-react";

import { CopyButton } from "@/components/shared/copy-button";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { NewsPart } from "@/features/news/components/news-bits";
import { Timeline, type TimelineItem } from "@/components/shared/timeline";
import { TitleIcon } from "@/components/shared/title-icon";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useSession } from "@/features/auth/components/session-provider";
import { Fact } from "@/features/people/components/fact";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { errorMessage } from "@/lib/api/client";
import { formatDateTime, formatDay } from "@/lib/format";
import { formatPaise } from "@/lib/money";

import { useOrder } from "../api/hooks";
import type {
  Address,
  Line,
  OrderDetail,
  OrderEmail,
  OrderEvent,
  Payment,
  Refund,
} from "../api/schemas";
import {
  emailText,
  engineText,
  methodText,
  piecesText,
  statusText,
} from "../lib/orders";
import { CancelOrderDialog } from "./cancel-order-dialog";
import { AddressChange } from "./order-address";
import { CameBackPart } from "./order-came-back";
import { FulfilPart } from "./order-fulfil";
import { InvoicePart } from "./order-invoice";
import { LabelsPart } from "./order-labels";
import { NotesPart } from "./order-hold";
import { RequestPart, TicketsPart } from "./order-request";
import { OrderStatus, STATUS_ICONS, TestMark } from "./order-parts";

function Part({
  title,
  icon: Icon,
  children,
}: {
  title: string;
  icon: LucideIcon;
  children: React.ReactNode;
}) {
  return (
    <section className="border-b border-border p-4 last:border-b-0 sm:p-5">
      <h3 className="mb-2 flex items-center gap-2 text-sm font-medium text-foreground">
        <TitleIcon icon={Icon} />
        {title}
      </h3>
      {children}
    </section>
  );
}

/** One proof line: a label, the id the payment engine gave, and a button to copy it for a search in its dashboard. */
function Proof({ label, value }: { label: string; value: string }) {
  if (!value) return null;
  return (
    <div className="flex items-center justify-between gap-2">
      <span className="grid min-w-0">
        <span className="tracking-label text-[0.6rem] uppercase text-muted-foreground">
          {label}
        </span>
        <span className="font-mono text-xs break-all text-foreground">
          {value}
        </span>
      </span>
      <CopyButton value={value} variant="ghost" className="shrink-0" />
    </div>
  );
}

function LineRow({ line }: { line: Line }) {
  const what = [line.size, line.colour].filter(Boolean).join(", ");
  const batch = line.batch_number
    ? [
        `Batch ${String(line.batch_number).padStart(2, "0")}`,
        piecesText(line.piece_nos),
        line.dispatch_by ? `leaves by ${formatDay(line.dispatch_by)}` : "",
      ]
        .filter(Boolean)
        .join(", ")
    : "";
  return (
    <li className="flex items-start justify-between gap-4 border-b border-border py-2.5 last:border-b-0">
      <span className="grid min-w-0 gap-0.5">
        <span className="text-sm text-foreground">{line.product_name}</span>
        <span className="text-xs text-muted-foreground">
          {[what, `${line.quantity} × ${formatPaise(line.unit_price_paise)}`]
            .filter(Boolean)
            .join(", ")}
        </span>
        {batch ? (
          <span className="text-xs text-muted-foreground">{batch}</span>
        ) : null}
      </span>
      <span className="text-sm tabular-nums">
        {formatPaise(line.line_total_paise)}
      </span>
    </li>
  );
}

function AddressPart({ address }: { address: Address }) {
  const lines = [
    address.line1,
    address.line2,
    address.landmark,
    [address.city, address.state, address.pincode].filter(Boolean).join(", "),
  ].filter(Boolean);
  return (
    <dl className="grid grid-cols-2 gap-x-4 gap-y-4">
      <div className="col-span-2 grid gap-0.5">
        <dt className="tracking-label text-[0.65rem] uppercase text-muted-foreground">
          Deliver to
        </dt>
        <dd className="text-sm text-foreground">
          {address.name}
          {lines.map((l) => (
            <span key={l} className="block text-muted-foreground">
              {l}
            </span>
          ))}
        </dd>
      </div>
      {address.phone ? (
        <Fact label="Mobile number" value={address.phone} />
      ) : null}
      {address.gstin ? <Fact label="GSTIN" value={address.gstin} /> : null}
      {address.note ? (
        <div className="col-span-2">
          <Fact label="Note for delivery" value={address.note} />
        </div>
      ) : null}
    </dl>
  );
}

/** One payment with its proof: how and when the money came, and the ids to find it in the payment engine. */
function PaymentRow({ payment }: { payment: Payment }) {
  const received = payment.status === "captured";
  const how = received
    ? `Money received${payment.method ? ` by ${methodText(payment.method)}` : ""}`
    : payment.status === "failed"
      ? "Payment failed"
      : "Payment started, no money yet";
  return (
    <li className="grid gap-2 border-b border-border py-3 last:border-b-0">
      <span className="flex justify-between gap-4 text-sm">
        <span
          className={
            received
              ? "font-medium text-foreground"
              : payment.status === "failed"
                ? "text-danger"
                : "text-muted-foreground"
          }
        >
          {how}
        </span>
        <span className="tabular-nums">
          {formatPaise(payment.amount_paise)}
        </span>
      </span>
      <span className="text-xs text-muted-foreground">
        {[
          engineText(payment.engine, payment.mode),
          received && payment.captured_at
            ? `received ${formatDateTime(new Date(payment.captured_at))}`
            : `started ${formatDateTime(new Date(payment.created_at))}`,
        ].join(", ")}
      </span>
      {payment.failure_reason ? (
        <span className="text-xs text-danger">{payment.failure_reason}</span>
      ) : null}
      <Proof label="Payment ID" value={payment.provider_payment_id} />
      <Proof
        label={
          payment.engine === "razorpay"
            ? "Razorpay order ID"
            : "Payment order ID"
        }
        value={payment.provider_order_id}
      />
    </li>
  );
}

const REFUND_WORDS: Record<string, string> = {
  pending: "Refund on its way",
  processed: "Refunded",
  failed: "Refund failed",
};

/** One refund with its proof: the refund id the payment engine gave, when, who and why. */
function RefundRow({ refund }: { refund: Refund }) {
  return (
    <li className="grid gap-2 border-b border-border py-3 last:border-b-0">
      <span className="flex justify-between gap-4 text-sm">
        <span
          className={
            refund.status === "failed"
              ? "text-danger"
              : "font-medium text-foreground"
          }
        >
          {REFUND_WORDS[refund.status] ?? refund.status}
        </span>
        <span className="tabular-nums">{formatPaise(refund.amount_paise)}</span>
      </span>
      <span className="text-xs text-muted-foreground">
        {[
          `by ${refund.by}`,
          refund.status === "processed"
            ? `refunded ${formatDateTime(new Date(refund.updated_at))}`
            : `asked ${formatDateTime(new Date(refund.created_at))}`,
        ].join(", ")}
      </span>
      <span className="text-xs text-muted-foreground">
        Reason: {refund.reason}
      </span>
      {refund.provider_refund_id ? (
        <Proof label="Refund ID" value={refund.provider_refund_id} />
      ) : (
        <span className="text-xs text-muted-foreground">
          No refund ID yet. It shows once the payment engine takes the refund.
        </span>
      )}
    </li>
  );
}

function EmailRow({ email }: { email: OrderEmail }) {
  return (
    <li className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-0.5 border-b border-border py-2.5 last:border-b-0">
      <span
        className={
          email.status === "sent"
            ? "text-sm text-foreground"
            : "text-sm text-danger"
        }
      >
        {emailText(email.kind, email.status)}
      </span>
      <span className="text-xs text-muted-foreground">
        {formatDateTime(new Date(email.at))}
      </span>
    </li>
  );
}

/** The order's steps, oldest first, led by when it was placed unless the first event already is the placing. */
export function timelineItems(
  o: Pick<OrderDetail, "created_at" | "timeline">,
): TimelineItem[] {
  const steps: TimelineItem[] = o.timeline.map((e: OrderEvent, i) => ({
    key: `${e.at}-${i}`,
    icon: STATUS_ICONS[e.to],
    // A note on the same state (a tracking correction) is titled by the state alone.
    title:
      e.from && e.from !== e.to
        ? `${statusText(e.from)} to ${statusText(e.to).toLowerCase()}`
        : statusText(e.to),
    meta: [`by ${e.by}`, formatDateTime(new Date(e.at)), e.note]
      .filter(Boolean)
      .join(", "),
    tone: e.to === "cancelled" ? "danger" : "default",
  }));
  if (o.timeline[0] && !o.timeline[0].from) return steps;
  return [
    {
      key: "placed",
      icon: ShoppingBag,
      title: "Order placed",
      meta: formatDateTime(new Date(o.created_at)),
    },
    ...steps,
  ];
}

export function OrderSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="grid gap-5 p-4 sm:p-5">
      {Array.from({ length: 6 }, (_, i) => (
        <div key={i} className="flex justify-between gap-4">
          <Skeleton className={`h-4 ${skeletonWidth(i)}`} />
          <Skeleton className="h-4 w-14" />
        </div>
      ))}
    </div>
  );
}

/** What Cancel and refund can do now: "cancel" an order that has not left us (paid or packed), "retry" a cancelled
 * one whose refund has not gone through, or nothing. The server checks the same. */
export function refundAction(o: OrderDetail): "cancel" | "retry" | null {
  if (o.status === "paid" || o.status === "packed") return "cancel";
  if (
    o.status === "cancelled" &&
    o.payments.some((p) => p.status === "captured") &&
    !o.refunds.some((r) => r.status === "processed")
  )
    return "retry";
  return null;
}

function SheetFooter({
  order,
  onAsk,
}: {
  order: OrderDetail;
  onAsk: () => void;
}) {
  const { can } = useSession();
  const action = refundAction(order);
  if (!action) return null;
  if (!can("orders.refund"))
    return (
      <p className="text-sm text-muted-foreground">
        Only owners and admins cancel and refund an order.
      </p>
    );
  return (
    <Button
      type="button"
      variant="outline"
      className="h-11 px-4 text-danger sm:h-9"
      onClick={onAsk}
    >
      {action === "retry" ? "Send the refund again" : "Cancel and refund"}
    </Button>
  );
}

/** One order: what was bought, where it goes, the proof of the money in and out, the emails and what happened. */
export function OrderSheet({
  id,
  onClose,
}: {
  id: string | null;
  onClose: () => void;
}) {
  const { can } = useSession();
  const order = useOrder(id);
  const o = order.data;
  const [asking, setAsking] = useState(false);
  const [done, showDone] = useTransientMessage(8000);
  const action = o ? refundAction(o) : null;

  return (
    <>
      <DetailSheet
        open={id !== null}
        onOpenChange={(v) => !v && onClose()}
        title={o ? o.number : "Order"}
        description={
          o ? `Placed ${formatDateTime(new Date(o.created_at))}` : undefined
        }
        footer={
          o && action ? (
            <SheetFooter order={o} onAsk={() => setAsking(true)} />
          ) : undefined
        }
      >
        {done ? (
          <p
            role="status"
            className="border-b border-border bg-surface px-4 py-3 text-sm text-foreground sm:px-5"
          >
            {done}
          </p>
        ) : null}
        {o ? (
          <>
            {/* Opening the order is seeing it is new (Blinking Dot); the row dot already led here. */}
            <NewsPart row={o.id} part="" dot={false}>
              <div className="flex flex-wrap items-center gap-2 border-b border-border p-4 sm:p-5">
                <OrderStatus status={o.status} />
                {o.is_test ? <TestMark /> : null}
                <span className="text-sm text-muted-foreground">
                  {[o.shopper, o.email].filter(Boolean).join(", ")}
                </span>
              </div>
            </NewsPart>
            <RequestPart
              order={o}
              onAccept={() => setAsking(true)}
              onDone={showDone}
            />
            <TicketsPart order={o} />
            <NewsPart row={o.id} part="parcel">
              <FulfilPart key={o.id} order={o} onDone={showDone} />
              <CameBackPart
                order={o}
                allowed={can("orders.fulfil")}
                canRefund={can("orders.refund")}
                onDone={showDone}
              />
            </NewsPart>
            <InvoicePart order={o} />
            <LabelsPart order={o} />
            <NotesPart order={o} onDone={showDone} />
            <Part title="What was bought" icon={ShoppingBag}>
              <ul aria-label="Pieces in this order">
                {o.lines.map((l) => (
                  <LineRow key={l.id} line={l} />
                ))}
              </ul>
              <dl className="mt-2 grid gap-1 text-sm">
                <div className="flex justify-between">
                  <dt className="text-muted-foreground">Delivery</dt>
                  <dd>
                    {o.shipping_paise ? formatPaise(o.shipping_paise) : "Free"}
                  </dd>
                </div>
                {o.discount_paise ? (
                  <div className="flex justify-between">
                    <dt className="text-muted-foreground">Discount</dt>
                    <dd className="tabular-nums">
                      {formatPaise(o.discount_paise)}
                    </dd>
                  </div>
                ) : null}
                <div className="flex justify-between font-medium">
                  <dt>Total</dt>
                  <dd className="tabular-nums">{formatPaise(o.total_paise)}</dd>
                </div>
              </dl>
            </Part>
            <Part title="Delivery" icon={MapPin}>
              {o.address ? (
                <AddressPart address={o.address} />
              ) : (
                <p className="text-sm text-muted-foreground">
                  {can("orders.view_contact")
                    ? "No address on this order yet."
                    : "Only owners, admins, operations and finance see who ordered, the address and phone."}
                </p>
              )}
              <AddressChange order={o} onDone={showDone} />
            </Part>
            <Part title="Money received" icon={IndianRupee}>
              {o.payments.length === 0 ? (
                <p className="text-sm text-muted-foreground">
                  No payment was started.
                </p>
              ) : (
                <ul aria-label="Payments of this order">
                  {o.payments.map((p) => (
                    <PaymentRow key={p.id} payment={p} />
                  ))}
                </ul>
              )}
            </Part>
            {o.refunds.length > 0 || o.cancel_reason ? (
              <NewsPart row={o.id} part="refund">
                {/* An order refunded after it left us (13b-3d) was returned, never cancelled. */}
                <Part
                  title={
                    o.status === "returned" ? "Refund" : "Cancel and refund"
                  }
                  icon={RotateCcw}
                >
                  {o.cancel_reason ? (
                    <p className="mb-2 text-sm text-foreground">
                      Cancelled
                      {o.cancelled_at
                        ? ` ${formatDateTime(new Date(o.cancelled_at))}`
                        : ""}
                      : {o.cancel_reason}
                    </p>
                  ) : null}
                  <ul aria-label="Refunds of this order">
                    {o.refunds.map((r) => (
                      <RefundRow key={r.id} refund={r} />
                    ))}
                  </ul>
                </Part>
              </NewsPart>
            ) : null}
            <Part title="Emails to the shopper" icon={Mail}>
              {o.emails.length === 0 ? (
                <p className="text-sm text-muted-foreground">
                  No email was sent for this order yet.
                </p>
              ) : (
                <ul aria-label="Emails sent for this order">
                  {o.emails.map((e, i) => (
                    <EmailRow key={`${e.at}-${i}`} email={e} />
                  ))}
                </ul>
              )}
            </Part>
            <Part title="Timeline" icon={History}>
              <Timeline
                label="What happened to this order"
                items={timelineItems(o)}
              />
            </Part>
          </>
        ) : order.error ? (
          <p role="alert" className="p-4 text-sm text-danger sm:p-5">
            {errorMessage(order.error)}
          </p>
        ) : (
          <OrderSkeleton />
        )}
      </DetailSheet>
      {asking && o && action ? (
        <CancelOrderDialog
          order={o}
          retry={action === "retry"}
          onClose={() => setAsking(false)}
          onDone={showDone}
        />
      ) : null}
    </>
  );
}

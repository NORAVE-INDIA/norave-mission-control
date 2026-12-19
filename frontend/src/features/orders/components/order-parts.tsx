import { CalendarRange, CircleDashed, CircleX, Clock, CreditCard, FlaskConical, Gift, Hourglass, IndianRupee, Landmark, Package, PackageCheck, RotateCcw, Smartphone, Truck, Undo2, Wallet, type LucideIcon } from "lucide-react";

import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import type { OrderRow } from "../api/schemas";
import { methodText, paymentText, statusText } from "../lib/orders";

const STYLE: Record<string, string> = {
  paid: "border-foreground text-foreground",
  pending_payment: "border-border text-muted-foreground",
  cancelled: "border-danger text-danger",
  refunded: "border-border text-muted-foreground",
};

/** One icon per order status, shared by the status pill and the order timeline. */
export const STATUS_ICONS: Record<string, LucideIcon> = {
  pending_payment: Clock,
  paid: IndianRupee,
  packed: Package,
  shipped: Truck,
  delivered: PackageCheck,
  cancelled: CircleX,
  returned: Undo2,
  refunded: RotateCcw,
};

/** The order's status. The words are always there, so colour and icon are never the only signal. */
export function OrderStatus({ status, className }: { status: string; className?: string }) {
  const Icon = STATUS_ICONS[status];
  return (
    <span className={cn("inline-flex h-5 w-fit shrink-0 items-center gap-1 rounded-4xl border px-2 text-xs font-medium whitespace-nowrap", STYLE[status] ?? "border-border text-foreground", className)}>
      {Icon ? <Icon aria-hidden className="size-3 shrink-0" strokeWidth={2} /> : null}
      {statusText(status)}
    </span>
  );
}

const METHOD_ICONS: Record<string, LucideIcon> = { test: FlaskConical, upi: Smartphone, card: CreditCard, netbanking: Landmark, wallet: Wallet, emi: CalendarRange, paylater: Clock };

/**
 * How an order was paid, short (E10b): the method's icon and name once paid ("UPI"), else Failed, Started or Not paid.
 * The full sentence stays for screen readers.
 */
export function PaymentMark({ status, method }: { status: string; method: string }) {
  const paid = status === "captured";
  const Icon = paid ? (METHOD_ICONS[method] ?? IndianRupee) : status === "failed" ? CircleX : status === "created" ? Hourglass : CircleDashed;
  const said = paid ? (method ? methodText(method).replace(/^the /, "") : "Paid") : status === "failed" ? "Failed" : status === "created" ? "Started" : "Not paid";
  const word = said.charAt(0).toUpperCase() + said.slice(1);
  return (
    <span className={cn("inline-flex items-center gap-1.5 text-sm whitespace-nowrap", status === "failed" ? "text-danger" : !paid && "text-muted-foreground")}>
      <Icon aria-hidden className="size-4 shrink-0" strokeWidth={1.5} />
      <span aria-hidden>{word}</span>
      <span className="sr-only">{paymentText(status, method)}</span>
    </span>
  );
}

/** A quiet mark on an order paid with the simulator or Razorpay's test mode, so it is never taken for real money. */
export function TestMark() {
  return <span className="inline-flex h-5 w-fit shrink-0 items-center border border-dashed border-border px-1.5 text-[0.65rem] tracking-label uppercase text-muted-foreground">Test</span>;
}

/** A gift (U7): no prices go in its box. Words and icon, so colour is never the only signal. */
export function GiftMark() {
  return (
    <span className="inline-flex h-5 w-fit shrink-0 items-center gap-1 rounded-4xl border border-foreground px-2 text-xs font-medium whitespace-nowrap text-foreground">
      <Gift aria-hidden className="size-3 shrink-0" strokeWidth={2} />
      Gift
    </span>
  );
}

/** Said where the shopper would be, for roles that may not see who ordered. */
export const HIDDEN = "Shopper hidden for your role";

/** The shopper's name, else their email, else why it is not shown. */
export function ShopperText({ order }: { order: OrderRow }) {
  const who = order.shopper || order.email;
  return <span className={cn("block truncate text-sm", !who && "text-muted-foreground")}>{who || HIDDEN}</span>;
}

/** Shown after an order step works, as a short line at the top of the order. */
export type Done = (message: string) => void;
/** What to fix per field, plus `form` for a message about the whole form. */
export type Errors = Record<string, string>;

/** The API's field messages, or one message for the form. */
export function errorsOf(err: unknown): Errors {
  return err instanceof ApiError && err.fields ? err.fields : { form: errorMessage(err) };
}

/** The line under a field: its error, else its hint. */
export function FieldNote({ id, error, hint }: { id: string; error?: string; hint?: string }) {
  return <p id={id} className={cn("text-xs", error ? "text-danger" : "text-muted-foreground")}>{error || hint || " "}</p>;
}

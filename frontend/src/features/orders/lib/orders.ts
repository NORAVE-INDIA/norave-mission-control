/** Words for orders on screen. */

import { countText } from "@/features/visits/lib/demand";

/** "today", "yesterday" or "4 days ago", counted in IST days. */
export function waited(days: number): string {
  if (days <= 0) return "today";
  if (days === 1) return "yesterday";
  return `${countText(days)} days ago`;
}

export const STATUS_LABELS: Record<string, string> = {
  pending_payment: "Waiting for payment",
  paid: "Paid",
  packed: "Packed",
  shipped: "On its way",
  delivered: "Delivered",
  cancelled: "Cancelled",
  returned: "Returned",
  refunded: "Refunded",
};

export const STATUS_CHOICES = [{ value: "", label: "Every status" }, ...Object.entries(STATUS_LABELS).map(([value, label]) => ({ value, label }))];

export function statusText(status: string): string {
  return STATUS_LABELS[status] ?? status;
}

// The simulator reports its payments as "test".
const METHODS: Record<string, string> = { test: "the simulator", upi: "UPI", card: "Card", netbanking: "Netbanking", wallet: "Wallet", emi: "EMI", paylater: "Pay later" };

export function methodText(method: string): string {
  return METHODS[method] ?? (method ? method[0].toUpperCase() + method.slice(1) : "");
}

/** How the last payment went, in words: "Paid by UPI", "Payment failed", "Payment started". */
export function paymentText(status: string, method: string): string {
  if (status === "captured") return method ? `Paid by ${methodText(method)}` : "Paid";
  if (status === "failed") return "Payment failed";
  if (status === "created") return "Payment started";
  return "No payment yet";
}

/** "Simulator", "Razorpay test" or "Razorpay". */
export function engineText(engine: string, mode: string): string {
  if (engine === "simulator") return "Simulator";
  if (engine === "razorpay") return mode === "live" ? "Razorpay" : "Razorpay test";
  return "Not chosen";
}

/** "Piece 07" or "Pieces 07, 08". */
export function piecesText(nos: number[]): string {
  if (nos.length === 0) return "";
  const list = nos.map((n) => String(n).padStart(2, "0")).join(", ");
  return nos.length === 1 ? `Piece ${list}` : `Pieces ${list}`;
}

/** The address part for the orders list. */
export function ordersQuery(f: { q: string; status: string; page: number; size: number }): string {
  const q = new URLSearchParams({ page: String(f.page), size: String(f.size) });
  if (f.q.trim()) q.set("q", f.q.trim());
  // A status, a list of its own (On hold, Asked to cancel) from the tabs, or the dashboard's Refunds tile list.
  if (STATUS_LABELS[f.status] || f.status === REFUNDS_LIST || TABS.some((t) => t.value && t.value === f.status)) q.set("status", f.status);
  return q.toString();
}

const EMAIL_KINDS: Record<string, string> = {
  paid: "Order confirmed email",
  unfilled: "Could not be filled email",
  cancelled: "Cancelled and refunded email",
  shipped: "On its way email",
  delivered: "Delivered email",
  tracking: "New tracking number email",
  address: "New delivery address email",
  new_date: "New dispatch date email",
  cancel_requested: "Cancellation requested email",
  kept: "Order goes ahead email",
  came_back: "Came back to us email",
  lost: "Lost on the way email",
  ticket_opened: "Help request received email",
  ticket_reply: "Help reply email",
  ticket_closed: "Help closed email",
  return_refused: "Return or exchange not accepted email",
  return_asked: "Return or exchange received email",
  return_pickup: "Return pickup booked email",
  return_settled: "Return or exchange settled email",
};

/** Real orders refunded in the last 7 days (D1): no tab, the dashboard's Refunds tile opens it. */
export const REFUNDS_LIST = "refunds";

/** The tabs of the orders list, in the order the work flows, in two groups: on the way out, then delivered or closed.
 * "" is every order. */
export const TABS = [
  { value: "paid", label: "To pack", group: "sending" },
  // The shopper asked to cancel (S10a1-2): left out of To pack until an owner or admin settles it.
  { value: "cancel_requested", label: "Asked to cancel", group: "sending" },
  { value: "packed", label: "Packed", group: "sending" },
  { value: "held", label: "On hold", group: "sending" },
  { value: "shipped", label: "On its way", group: "sending" },
  { value: "delivered", label: "Delivered", group: "closed" },
  // A return or exchange in progress (5b2), those waiting for an answer first; the orders stay under Delivered too.
  { value: "returns", label: "Return requests", group: "closed" },
  { value: "cancelled", label: "Cancelled", group: "closed" },
  { value: "returned", label: "Returned", group: "closed" },
  { value: "refunded", label: "Refunded", group: "closed" },
  { value: "", label: "All", group: "closed" },
] as const;

/** The two groups of tabs, named on wider screens. */
export const TAB_GROUPS = [
  { group: "sending", label: "Sending" },
  { group: "closed", label: "Delivered and closed" },
] as const;

/** A return or exchange in progress on a row, in a few words: waiting for an answer, approved, or on its way back. */
export function returnRowText(state: string, exchange: boolean): string {
  const what = exchange ? "exchange" : "return";
  if (state === "asked") return `Asked to ${what}`;
  if (state === "approved") return exchange ? "Exchange approved" : "Return approved";
  if (state === "arrived") return "Back with us";
  return exchange ? "Exchange in progress" : "Return in progress";
}

/** Today in IST as YYYY-MM-DD. */
export function todayIst(now = new Date()): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kolkata", year: "numeric", month: "2-digit", day: "2-digit" }).format(now);
}

/** Whether an order to pack is past the day it should have left us. */
export function isLate(leaveBy: string, now = new Date()): boolean {
  return leaveBy !== "" && leaveBy < todayIst(now);
}

/** "Cancelled and refunded email sent", "... not sent, email is not set up on the store", "... could not be sent". */
export function emailText(kind: string, status: string): string {
  const what = EMAIL_KINDS[kind] ?? "Order email";
  if (status === "sent") return `${what} sent`;
  if (status === "not_set_up") return `${what} not sent, email is not set up on the store`;
  return `${what} could not be sent`;
}

/** Whether a refund still has to be sent for money that came in: none has gone through, and none is already with
 * Razorpay on its way (pending with its refund id). A failed refund, or one that never reached Razorpay, is sent again. */
export function refundToSend(o: { payments: { status: string }[]; refunds: { status: string; provider_refund_id?: string }[] }): boolean {
  if (!o.payments.some((p) => p.status === "captured")) return false;
  return !o.refunds.some((r) => r.status === "processed" || (r.status === "pending" && !!r.provider_refund_id));
}

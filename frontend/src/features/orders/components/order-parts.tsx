import { CircleX, Clock, IndianRupee, Package, PackageCheck, RotateCcw, Truck, Undo2, type LucideIcon } from "lucide-react";

import { cn } from "@/lib/utils";

import type { OrderRow } from "../api/schemas";
import { statusText } from "../lib/orders";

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

/** A quiet mark on an order paid with the simulator or Razorpay's test mode, so it is never taken for real money. */
export function TestMark() {
  return <span className="inline-flex h-5 w-fit shrink-0 items-center border border-dashed border-border px-1.5 text-[0.65rem] tracking-label uppercase text-muted-foreground">Test</span>;
}

/** Said where the shopper would be, for roles that may not see who ordered. */
export const HIDDEN = "Shopper hidden for your role";

/** The shopper's name, else their email, else why it is not shown. */
export function ShopperText({ order }: { order: OrderRow }) {
  const who = order.shopper || order.email;
  return <span className={cn("block truncate text-sm", !who && "text-muted-foreground")}>{who || HIDDEN}</span>;
}

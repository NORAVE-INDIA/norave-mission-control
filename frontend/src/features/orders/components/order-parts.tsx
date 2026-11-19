import { cn } from "@/lib/utils";

import { statusText } from "../lib/orders";

const STYLE: Record<string, string> = {
  paid: "border-foreground text-foreground",
  pending_payment: "border-border text-muted-foreground",
  cancelled: "border-danger text-danger",
  refunded: "border-border text-muted-foreground",
};

/** The order's status. The words are always there, so colour is never the only signal. */
export function OrderStatus({ status, className }: { status: string; className?: string }) {
  return (
    <span className={cn("inline-flex h-5 w-fit shrink-0 items-center rounded-4xl border px-2 text-xs font-medium whitespace-nowrap", STYLE[status] ?? "border-border text-foreground", className)}>
      {statusText(status)}
    </span>
  );
}

/** A quiet mark on an order paid with the simulator or Razorpay's test mode, so it is never taken for real money. */
export function TestMark() {
  return <span className="inline-flex h-5 w-fit shrink-0 items-center border border-dashed border-border px-1.5 text-[0.65rem] tracking-label uppercase text-muted-foreground">Test</span>;
}

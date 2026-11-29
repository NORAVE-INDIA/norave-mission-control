"use client";

import { Download, ExternalLink, FileText } from "lucide-react";
import Link from "next/link";

import { TitleIcon } from "@/components/shared/title-icon";
import { buttonVariants } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { apiUrl } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import type { OrderDetail } from "../api/schemas";

/** The order's GST invoice (13c-1), issued when the order is packed. */

const BUTTON = "h-11 px-4 sm:h-9";
const PRESS = "transition-transform duration-150 ease-out active:scale-[0.97]";

/** Packed or later: the order has its invoice, or a test copy for a test order. */
const AFTER_PACKING = new Set(["packed", "shipped", "delivered", "returned"]);

function invoiceUrl(orderId: string, view = false): string {
  return apiUrl(`/v1/orders/${encodeURIComponent(orderId)}/invoice${view ? "?view=1" : ""}`);
}

function PrintButtons({ orderId, label }: { orderId: string; label: string }) {
  return (
    <div className="flex flex-wrap gap-2">
      <a href={invoiceUrl(orderId)} className={cn(buttonVariants(), BUTTON, PRESS, "gap-2")}>
        <Download aria-hidden className="size-4" />
        {label}
      </a>
      <a href={invoiceUrl(orderId, true)} target="_blank" rel="noopener" className={cn(buttonVariants({ variant: "outline" }), BUTTON, PRESS, "gap-2")}>
        <ExternalLink aria-hidden className="size-4" />
        Open
      </a>
    </div>
  );
}

export function InvoicePart({ order }: { order: OrderDetail }) {
  const { can } = useSession();
  const allowed = can("orders.fulfil") || can("invoices.view");
  const inv = order.invoice;
  const packed = AFTER_PACKING.has(order.status);
  if (!inv && !packed) return null;

  let body: React.ReactNode;
  if (!allowed) {
    body = <p className="text-sm text-muted-foreground">Only owners, admins, operations and finance see and print the order&apos;s invoice.</p>;
  } else if (order.is_test) {
    body = (
      <>
        <p className="text-sm text-muted-foreground">A test order never takes an invoice number. Its test copy shows how the invoice will look, marked as a test.</p>
        <PrintButtons orderId={order.id} label="Download test copy" />
      </>
    );
  } else if (inv) {
    body = (
      <>
        <p className="text-sm text-foreground">
          Tax invoice <span className="font-mono">{inv.number}</span>
          {inv.status === "cancelled" ? <span className="text-muted-foreground">, cancelled with the order. Its number stays used.</span> : null}
        </p>
        <PrintButtons orderId={order.id} label="Download invoice" />
        {can("invoices.view") ? (
          <Link href={`/invoices/${inv.id}`} className="w-fit text-sm text-muted-foreground underline underline-offset-4 hover:text-foreground">
            See it in Invoices
          </Link>
        ) : null}
      </>
    );
  } else {
    body = <p className="text-sm text-muted-foreground">This order was packed before invoices were made at packing, so it has none here.</p>;
  }

  return (
    <section className="border-b border-border p-4 sm:p-5">
      <h3 className="mb-2 flex items-center gap-2 text-sm font-medium text-foreground">
        <TitleIcon icon={FileText} />
        Invoice
      </h3>
      <div className="grid gap-3">{body}</div>
    </section>
  );
}

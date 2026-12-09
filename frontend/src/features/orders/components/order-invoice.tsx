"use client";

import { Download, ExternalLink, FileText } from "lucide-react";
import Link from "next/link";

import { PRESS } from "@/components/shared/press";
import { TitleIcon } from "@/components/shared/title-icon";
import { buttonVariants } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { marginHref } from "@/features/finance/lib/margin";
import { apiUrl } from "@/lib/api/client";
import { formatDay } from "@/lib/format";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import type { OrderDetail } from "../api/schemas";
import { EwayPart } from "./order-eway";

/** The order's GST papers: the invoice issued when it is packed (13c-1), and the receipt and refund vouchers the store
 * numbers when the money comes in and goes back (13c-4). */

const BUTTON = "h-11 px-4 sm:h-9";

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
  if (!inv && !packed && order.vouchers.length === 0) return null;

  let body: React.ReactNode = null;
  if (!inv && !packed) {
    body = null;
  } else if (!allowed) {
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
        {inv.eway_needed && inv.status === "issued" ? <EwayPart order={order} /> : null}
        {/* Every credit note: the whole order refunded after it left us (13b-3d), or one per settled return (5b5). */}
        {(inv.credit_notes.length > 0 ? inv.credit_notes : inv.credit_note ? [inv.credit_note] : []).map((cn) => (
          <div key={cn.id} className="grid gap-1 border-l-2 border-border pl-3">
            <p className="text-sm text-foreground">
              Credit note <span className="font-mono">{cn.number}</span>, {formatDay(cn.date)}
              {cn.total_paise > 0 ? `, ${formatPaise(cn.total_paise)}` : ""}
            </p>
            <p className="text-xs text-muted-foreground">{cn.reason}</p>
            <a
              href={apiUrl(`/v1/orders/${encodeURIComponent(order.id)}/credit-note?note=${encodeURIComponent(cn.id)}`)}
              className="inline-flex min-h-11 w-fit items-center gap-1.5 text-sm text-foreground underline underline-offset-4 sm:min-h-9"
            >
              <Download aria-hidden className="size-4" />
              Download credit note {cn.number}
            </a>
          </div>
        ))}
        {can("invoices.view") ? (
          <Link href={`/invoices/${inv.id}`} className="w-fit text-sm text-muted-foreground underline underline-offset-4 hover:text-foreground">
            See it in Invoices
          </Link>
        ) : null}
        {can("money.view") && can("costs.view") && inv.status === "issued" ? (
          // What the order earned after its pieces, Razorpay's fee and any refund (13b).
          <Link href={marginHref({ order: order.id })} className="w-fit text-sm text-muted-foreground underline underline-offset-4 hover:text-foreground">
            See what it earned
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
        Invoice and receipts
      </h3>
      <div className="grid gap-3">
        {order.vouchers.length > 0 ? (
          <ul className="grid gap-1" aria-label="Receipts">
            {order.vouchers.map((v) => (
              <li key={v.number} className="text-sm text-foreground">
                {v.kind === "receipt" ? "Receipt" : "Refund voucher"} <span className="font-mono">{v.number}</span>
                <span className="text-muted-foreground">, {formatPaise(v.amount_paise)} on {formatDay(v.issued_on)}</span>
              </li>
            ))}
          </ul>
        ) : null}
        {body}
      </div>
    </section>
  );
}

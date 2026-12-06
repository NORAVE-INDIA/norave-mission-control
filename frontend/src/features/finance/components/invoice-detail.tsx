"use client";

import { ReceiptText, Truck } from "lucide-react";
import Link from "next/link";
import { useId, useState } from "react";

import { EmptyState } from "@/components/shared/empty-state";
import { FormModal } from "@/components/shared/form-modal";
import { PageHeader } from "@/components/shared/page-header";
import { Button, buttonVariants } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";
import { cn } from "@/lib/utils";

import { useCancelInvoice, useInvoice, type Invoice } from "../api/invoices";
import { BUTTON } from "@/components/shared/form-bits";
import { InvoiceActions } from "./invoice-actions";
import { InvoiceEditor } from "./invoice-editor";
import { InvoicePaper } from "./invoice-paper";
import { InvoiceStatus } from "./invoices-view";

/** Mirrors the invoice page: a header line, the paper and the history beside it. */
export function InvoiceSkeleton() {
  return (
    <div aria-busy aria-label="Loading" className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_20rem]">
      <div className="grid gap-4 border border-border p-6">
        {Array.from({ length: 6 }, (_, i) => (
          <Skeleton key={i} className={cn("h-4", skeletonWidth(i))} />
        ))}
        <Skeleton className="h-40 w-full" />
      </div>
      <div className="grid content-start gap-3 border border-border p-4">
        {Array.from({ length: 4 }, (_, i) => (
          <Skeleton key={i} className={cn("h-3", skeletonWidth(i + 1))} />
        ))}
      </div>
    </div>
  );
}

const EVENT: Record<string, string> = { created: "Started", edited: "Saved", issued: "Issued", cancelled: "Cancelled", discarded: "Discarded", downloaded: "Downloaded", emailed: "Emailed", printed: "Printed" };

function History({ events }: { events: Invoice["events"] }) {
  return (
    <section aria-labelledby="invoice-history" className="grid content-start gap-3">
      <h2 id="invoice-history" className="font-display text-lg text-foreground">
        History
      </h2>
      <ol className="divide-y divide-border border border-border">
        {events.map((e, i) => (
          <li key={i} className="grid gap-0.5 px-4 py-3 text-sm">
            <span className="text-foreground">{e.kind === "cancelled" ? `Cancelled: ${e.detail}` : e.detail || EVENT[e.kind] || e.kind}</span>
            <span className="text-xs text-muted-foreground">
              {e.actor_name}, {formatStamp(e.at)}
            </span>
          </li>
        ))}
      </ol>
    </section>
  );
}

function CancelDialog({ invoice, open, onOpenChange, onDone }: { invoice: Invoice; open: boolean; onOpenChange: (o: boolean) => void; onDone: (msg: string) => void }) {
  const id = useId();
  const cancel = useCancelInvoice(invoice.id);
  const [reason, setReason] = useState("");
  const fieldError = cancel.error instanceof ApiError ? cancel.error.fields?.reason : undefined;
  return (
    <FormModal
      open={open}
      onOpenChange={(o) => {
        if (!o) cancel.reset();
        onOpenChange(o);
      }}
      title={`Cancel ${invoice.number}?`}
      description="Cancel only when the goods were not sent and the invoice is not in a GST return yet. Otherwise a credit note is needed. The number stays used and the invoice stays on record, marked cancelled."
      submitLabel="Mark as cancelled"
      savingLabel="Cancelling"
      destructive
      pending={cancel.isPending}
      error={cancel.error && !fieldError ? errorMessage(cancel.error) : null}
      onSubmit={() => cancel.mutateAsync(reason).then(() => { onOpenChange(false); onDone(`${invoice.number} is cancelled.`); }, () => undefined)}
    >
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-reason`}>Why</Label>
        <Textarea id={`${id}-reason`} value={reason} maxLength={300} rows={3} disabled={cancel.isPending} aria-invalid={!!fieldError} aria-describedby={`${id}-note`} onChange={(e) => setReason(e.target.value)} />
        <p id={`${id}-note`} className={cn("text-xs", fieldError ? "text-danger" : "text-muted-foreground")}>
          {fieldError || "Kept with the invoice, for example: goods not sent."}
        </p>
      </div>
    </FormModal>
  );
}

function IssuedView({ invoice }: { invoice: Invoice }) {
  const { can } = useSession();
  const [cancelling, setCancelling] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const when = invoice.status === "cancelled" ? `Cancelled by ${invoice.cancelled_by_name}, ${formatStamp(invoice.cancelled_at)}` : `Issued by ${invoice.issued_by_name}, ${formatStamp(invoice.issued_at)}`;
  return (
    <>
      <PageHeader
        title={invoice.number ?? "Invoice"}
        description={when}
        action={
          <div className="flex flex-wrap items-center gap-2">
            <InvoiceStatus status={invoice.status} />
            {invoice.status === "issued" && can("invoices.cancel") ? (
              <Button variant="outline" className={BUTTON} onClick={() => setCancelling(true)}>
                Cancel invoice
              </Button>
            ) : null}
          </div>
        }
      />
      <p role="status" aria-live="polite" className="sr-only">
        {notice}
      </p>
      <InvoiceActions invoice={invoice} onNotice={setNotice} />
      {invoice.status === "issued" && invoice.eway_needed ? (
        <p className="mb-4 flex items-start gap-2 border border-border bg-surface px-4 py-3 text-sm text-foreground">
          <Truck aria-hidden className="mt-0.5 size-4 shrink-0" strokeWidth={1.5} />
          <span>
            Over the e-way bill limit, so the parcel needs an e-way bill before it ships.
            {invoice.source === "order" ? " Its number is typed on the order when it is packed. " : " Make it on the e-way bill portal before the goods move."}
            {invoice.source === "order" && invoice.reference ? (
              <Link href={`/orders?q=${encodeURIComponent(invoice.reference)}`} className="underline underline-offset-4">
                Open order {invoice.reference}
              </Link>
            ) : null}
          </span>
        </p>
      ) : null}
      {invoice.status === "cancelled" && invoice.cancel_reason ? (
        <p className="mb-4 border border-border bg-surface px-4 py-3 text-sm text-foreground">Cancelled because: {invoice.cancel_reason}</p>
      ) : null}
      <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_20rem]">
        <InvoicePaper
          seller={invoice.seller}
          status={invoice.status}
          number={invoice.number}
          date={invoice.invoice_date || null}
          input={invoice}
          placeCode={invoice.place_of_supply}
          placeName={invoice.place_of_supply_name}
          interstate={invoice.interstate}
          lines={invoice.saved_lines.map((l) => ({ ...l, rate_bp: l.rate_applied_bp }))}
          totals={invoice.totals}
          words={invoice.amount_words}
          hsn={invoice.hsn_summary}
        />
        <History events={invoice.events} />
      </div>
      {cancelling ? <CancelDialog invoice={invoice} open={cancelling} onOpenChange={setCancelling} onDone={setNotice} /> : null}
    </>
  );
}

/** One invoice: a draft opens in the editor, an issued or cancelled one shows as it prints, with its history. */
export function InvoiceDetail({ id }: { id: string }) {
  const inv = useInvoice(id);
  if (inv.isPending) {
    return (
      <>
        <PageHeader title="Invoice" />
        <InvoiceSkeleton />
      </>
    );
  }
  if (inv.error || !inv.data) {
    const missing = inv.error instanceof ApiError && inv.error.status === 404;
    return (
      <div className="border border-border">
        <EmptyState
          icon={ReceiptText}
          title={missing ? "That invoice was not found" : "The invoice did not load"}
          text={missing ? "It may have a different link. Search for it in the list." : errorMessage(inv.error)}
          action={
            missing ? (
              <Link href="/invoices" className={cn(buttonVariants({ variant: "outline" }), BUTTON)}>
                Back to invoices
              </Link>
            ) : (
              <Button variant="outline" className={BUTTON} onClick={() => void inv.refetch()}>
                Try again
              </Button>
            )
          }
        />
      </div>
    );
  }
  if (inv.data.status === "draft") {
    return (
      <>
        <PageHeader title="Draft invoice" description="It gets its number when it is issued. Until then it can change." />
        <InvoiceEditor key={inv.data.id} invoice={inv.data} />
      </>
    );
  }
  return <IssuedView invoice={inv.data} />;
}

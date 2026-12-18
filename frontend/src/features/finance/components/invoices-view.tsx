"use client";

import { Ban, CircleCheck, FilePen, Files, FileText, Package, Plus, ReceiptText, ShoppingBag, Tag, Trash2, Truck, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { createElement, memo, useId, useMemo } from "react";

import { DateField } from "@/components/shared/date-field";
import { SwipeRow } from "@/components/shared/swipe-row";
import { DebouncedSearch } from "@/components/shared/debounced-search";
import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { StateMark, type Tone } from "@/components/shared/state-mark";
import { Pagination } from "@/components/shared/pagination";
import { Button, buttonVariants } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Tabs, TabsList, TabsTab } from "@/components/ui/tabs";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { formatDate } from "@/lib/format";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { SOURCE_LABEL, STATUS_LABEL, useInvoices, type InvoiceRow } from "../api/invoices";
import { BUTTON } from "@/components/shared/form-bits";

// Issued is the good end; a draft still waits for its number; cancelled is a problem undone; discarded is quiet (E10d).
const STATUS_LOOK: Record<InvoiceRow["status"], { icon: LucideIcon; tone: Tone }> = {
  draft: { icon: FilePen, tone: "wait" },
  issued: { icon: CircleCheck, tone: "good" },
  cancelled: { icon: Ban, tone: "bad" },
  discarded: { icon: Trash2, tone: "off" },
};

const TABS = [
  { value: "", label: "All", icon: Files },
  { value: "draft", label: "Drafts", icon: STATUS_LOOK.draft.icon },
  { value: "issued", label: "Issued", icon: STATUS_LOOK.issued.icon },
  { value: "cancelled", label: "Cancelled", icon: STATUS_LOOK.cancelled.icon },
  { value: "discarded", label: "Discarded", icon: STATUS_LOOK.discarded.icon },
] as const;

// Where an invoice came from, as a small icon before its reference.
const SOURCE_ICONS: Record<string, LucideIcon> = { blank: FileText, product: Tag, order: ShoppingBag, amazon_order: Package };
const DATE = /^\d{4}-\d{2}-\d{2}$/;

function day(d: string | null): string {
  return d ? formatDate(new Date(`${d}T12:00:00+05:30`)) : "Not issued";
}

export const InvoiceStatus = memo(function InvoiceStatus({ status }: { status: InvoiceRow["status"] }) {
  return (
    <StateMark icon={STATUS_LOOK[status].icon} tone={STATUS_LOOK[status].tone}>
      {STATUS_LABEL[status]}
    </StateMark>
  );
});

/** An issued invoice over its e-way bill limit (13e): the parcel needs an e-way bill before it ships. */
function EwayMark({ row }: { row: InvoiceRow }) {
  if (!row.eway_needed || row.status !== "issued") return null;
  return (
    <StateMark icon={Truck} tone="look">
      E-way bill
    </StateMark>
  );
}

function Who({ row }: { row: InvoiceRow }) {
  return (
    <span className="grid min-w-0">
      <span className="truncate text-foreground">{row.buyer_name || "No buyer yet"}</span>
      {row.reference ? (
        <span className="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
          {createElement(SOURCE_ICONS[row.source] ?? ShoppingBag, { "aria-hidden": true, className: "size-3.5 shrink-0", strokeWidth: 1.5 })}
          <span className="truncate">{`${SOURCE_LABEL[row.source] ?? "Order"} ${row.reference}`}</span>
        </span>
      ) : null}
    </span>
  );
}

/** Invoices: one search box (number, order, phone, email, name, SKU or amount), status tabs and a date range. */
export function InvoicesView() {
  const id = useId();
  const router = useRouter();
  const { can } = useSession();
  const { params, page, size, go } = useListParams();
  const status = TABS.some((t) => t.value === params.get("status")) ? (params.get("status") ?? "") : "";
  const q = params.get("q") ?? "";
  const from = DATE.test(params.get("from") ?? "") ? (params.get("from") ?? "") : "";
  const to = DATE.test(params.get("to") ?? "") ? (params.get("to") ?? "") : "";
  const list = useInvoices({ q, status, from, to, page, size });
  const filtered = q !== "" || status !== "" || from !== "" || to !== "";

  const columns = useMemo<Column<InvoiceRow>[]>(
    () => [
      {
        id: "number",
        header: "Number",
        className: "tabular-nums",
        cell: (r) => (
          <Link href={`/invoices/${r.id}`} className="font-medium text-foreground underline-offset-4 hover:underline">
            {r.number ?? "Draft"}
          </Link>
        ),
      },
      { id: "date", header: "Date", className: "tabular-nums", cell: (r) => <span className="text-sm">{day(r.invoice_date)}</span> },
      { id: "buyer", header: "Buyer", cell: (r) => <Who row={r} /> },
      { id: "total", header: "Total", className: "text-right tabular-nums", cell: (r) => <span className="text-sm">{formatPaise(r.total_paise)}</span> },
      {
        id: "status",
        header: "Status",
        cell: (r) => (
          <span className="flex flex-wrap items-center gap-1.5">
            <InvoiceStatus status={r.status} />
            <EwayMark row={r} />
          </span>
        ),
      },
    ],
    [],
  );

  return (
    <>
      <PageHeader
        title="Invoices"
        description="GST invoices for sales on the store, on Amazon or anywhere else. An issued invoice never changes."
        action={
          can("invoices.issue") ? (
            <Link href="/invoices/new" className={cn(buttonVariants(), BUTTON, "gap-2")}>
              <Plus aria-hidden strokeWidth={1.5} className="size-4" />
              Create an invoice
            </Link>
          ) : null
        }
      />
      <div className="mb-4 grid min-w-0 gap-3">
        <SwipeRow watch={status}>
        <Tabs value={status} onValueChange={(v) => go({ status: String(v), page: "" })} className="shrink-0">
          <TabsList aria-label="Invoices by status" className="w-max">
            {TABS.map((t) => (
              <TabsTab key={t.value} value={t.value} className="gap-1.5">
                {createElement(t.icon, { "aria-hidden": true, className: "size-3.5", strokeWidth: 1.5 })}
                {t.label}
              </TabsTab>
            ))}
          </TabsList>
        </Tabs>
        </SwipeRow>
        <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_auto_auto] md:items-end">
          <DebouncedSearch value={q} onCommit={(v) => go({ q: v, page: "" })} label="Search invoices" placeholder="Number, order, phone, email, name, SKU or amount" className="min-w-0" />
          <div className="grid gap-1.5">
            <Label htmlFor={`${id}-from`} className="text-xs text-muted-foreground">
              From
            </Label>
            <DateField id={`${id}-from`} label="From" placeholder="Any day" clearable value={from} max={to || undefined} onChange={(v) => go({ from: v, page: "" })} className="sm:w-40" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor={`${id}-to`} className="text-xs text-muted-foreground">
              To
            </Label>
            <DateField id={`${id}-to`} label="To" placeholder="Any day" clearable value={to} min={from || undefined} onChange={(v) => go({ to: v, page: "" })} className="sm:w-40" />
          </div>
        </div>
      </div>
      {list.isPending ? (
        <div className="border border-border">
          <EntityTableSkeleton columns={5} />
        </div>
      ) : list.error ? (
        <div className="border border-border">
          <LoadFailed icon={ReceiptText} title="The invoices did not load" error={list.error} onRetry={() => void list.refetch()} />
        </div>
      ) : list.data.items.length === 0 ? (
        <div className="border border-border">
          <EmptyState
            icon={ReceiptText}
            title={filtered ? "No invoice matches" : "No invoices yet"}
            text={filtered ? "Try other words, another tab or a wider date range." : "Create one for a sale on the store, on Amazon or by hand."}
            action={
              filtered ? (
                <Button variant="outline" className={BUTTON} onClick={() => go({ q: "", status: "", from: "", to: "", page: "" })}>
                  Show every invoice
                </Button>
              ) : can("invoices.issue") ? (
                <Link href="/invoices/new" className={cn(buttonVariants(), BUTTON)}>
                  Create an invoice
                </Link>
              ) : undefined
            }
          />
        </div>
      ) : (
        <div className={cn("transition-opacity duration-150", list.isPlaceholderData && "opacity-60")}>
          <EntityTable
            label="Invoices"
            columns={columns}
            rows={list.data.items}
            rowKey={(r) => r.id}
            onRowClick={(r) => router.push(`/invoices/${r.id}`)}
            renderCard={(r) => (
              <Link href={`/invoices/${r.id}`} className="grid gap-2">
                <span className="flex items-baseline justify-between gap-3">
                  <span className="font-medium text-foreground tabular-nums">{r.number ?? "Draft"}</span>
                  <span className="text-sm tabular-nums">{formatPaise(r.total_paise)}</span>
                </span>
                <Who row={r} />
                <span className="flex flex-wrap items-center gap-2">
                  <InvoiceStatus status={r.status} />
                  <EwayMark row={r} />
                  <span className="text-xs text-muted-foreground tabular-nums">{day(r.invoice_date)}</span>
                </span>
              </Link>
            )}
          />
          <Pagination page={page} size={size} total={list.data.total} onPageChange={(p) => go({ page: String(p) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
        </div>
      )}
    </>
  );
}

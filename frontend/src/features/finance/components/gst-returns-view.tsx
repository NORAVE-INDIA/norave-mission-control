"use client";

import {
  MarkAllSeen,
  NewsElsewhere,
  NewsPart,
} from "@/features/news/components/news-bits";
import {
  Download,
  FileCheck2,
  Landmark,
  ReceiptText,
  Scale,
} from "lucide-react";
import { useId } from "react";

import {
  EntityTable,
  EntityTableSkeleton,
  type Column,
} from "@/components/shared/entity-table";
import { BUTTON } from "@/components/shared/form-bits";
import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { PageHeader } from "@/components/shared/page-header";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { errorMessage } from "@/lib/api/client";
import { formatDay } from "@/lib/format";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import {
  useDownloadGstReturn,
  useGstReturn,
  type GstReturn,
  type HsnRow,
  type InvoiceRate,
  type NoteRate,
  type StateRate,
} from "../api/gst-returns";

const MONTH = /^\d{4}-(0[1-9]|1[0-2])$/;
const monthFmt = new Intl.DateTimeFormat("en-IN", {
  month: "long",
  year: "numeric",
  timeZone: "Asia/Kolkata",
});

/** This month in IST, then the eleven before it, never before January 2025 (the first month that can be asked for). */
export function recentMonths(
  now = new Date(),
): { value: string; label: string }[] {
  const ist = new Date(now.getTime() + 5.5 * 3600_000);
  const out: { value: string; label: string }[] = [];
  for (let i = 0; i < 12; i++) {
    const d = new Date(
      Date.UTC(ist.getUTCFullYear(), ist.getUTCMonth() - i, 15),
    );
    if (d.getUTCFullYear() < 2025) break;
    out.push({
      value: `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}`,
      label: monthFmt.format(d),
    });
  }
  return out;
}

const rate = (bp: number) => `${bp / 100}%`;
const place = (code: string, name: string) => (name ? `${code} ${name}` : code);
const tax = (r: {
  igst_paise: number;
  cgst_paise: number;
  sgst_paise: number;
}) => r.igst_paise + r.cgst_paise + r.sgst_paise;
const money = (paise: number) => (
  <span className="text-sm tabular-nums">{formatPaise(paise)}</span>
);
const text = (v: string) => <span className="text-sm">{v}</span>;

/** A row as a card on phones: every column as a label and its value. */
function cardOf<T>(columns: Column<T>[]) {
  function Card(row: T) {
    return (
      <dl className="grid grid-cols-2 gap-x-4 gap-y-2">
        {columns.map((c) => (
          <div key={c.id} className="min-w-0">
            <dt className="tracking-label text-[0.6rem] uppercase text-muted-foreground">
              {c.header}
            </dt>
            <dd className="min-w-0 break-words">{c.cell(row)}</dd>
          </div>
        ))}
      </dl>
    );
  }
  return Card;
}

const INVOICE_COLUMNS: Column<InvoiceRate>[] = [
  {
    id: "number",
    header: "Invoice",
    className: "tabular-nums",
    cell: (r) => text(r.number),
  },
  {
    id: "date",
    header: "Date",
    className: "tabular-nums",
    cell: (r) => text(formatDay(r.date)),
  },
  {
    id: "place",
    header: "Place of supply",
    cell: (r) => text(place(r.place_of_supply, r.place_name)),
  },
  {
    id: "rate",
    header: "Rate",
    className: "text-right tabular-nums",
    cell: (r) => text(rate(r.rate_bp)),
  },
  {
    id: "value",
    header: "Invoice value",
    className: "text-right",
    cell: (r) => money(r.invoice_paise),
  },
  {
    id: "taxable",
    header: "Taxable value",
    className: "text-right",
    cell: (r) => money(r.taxable_paise),
  },
  {
    id: "tax",
    header: "Tax",
    className: "text-right",
    cell: (r) => money(tax(r)),
  },
];
const B2B_COLUMNS: Column<InvoiceRate>[] = [
  {
    id: "gstin",
    header: "Buyer GSTIN",
    className: "tabular-nums",
    cell: (r) => (
      <span className="grid">
        <span className="text-sm">{r.gstin}</span>
        <span className="text-xs text-muted-foreground">{r.buyer}</span>
      </span>
    ),
  },
  ...INVOICE_COLUMNS,
];
const NOTE_COLUMNS: Column<NoteRate>[] = [
  {
    id: "number",
    header: "Credit note",
    className: "tabular-nums",
    cell: (r) => text(r.number),
  },
  {
    id: "date",
    header: "Date",
    className: "tabular-nums",
    cell: (r) => text(formatDay(r.date)),
  },
  {
    id: "invoice",
    header: "Against invoice",
    className: "tabular-nums",
    cell: (r) => (
      <span className="grid">
        <span className="text-sm">{r.invoice}</span>
        <span className="text-xs text-muted-foreground">
          {formatDay(r.invoice_date)}
        </span>
      </span>
    ),
  },
  {
    id: "place",
    header: "Place of supply",
    cell: (r) => text(place(r.place_of_supply, r.place_name)),
  },
  {
    id: "rate",
    header: "Rate",
    className: "text-right tabular-nums",
    cell: (r) => text(rate(r.rate_bp)),
  },
  {
    id: "value",
    header: "Note value",
    className: "text-right",
    cell: (r) => money(r.note_paise),
  },
  {
    id: "taxable",
    header: "Taxable value",
    className: "text-right",
    cell: (r) => money(r.taxable_paise),
  },
  {
    id: "tax",
    header: "Tax",
    className: "text-right",
    cell: (r) => money(tax(r)),
  },
];
const CDNR_COLUMNS: Column<NoteRate>[] = [
  {
    id: "gstin",
    header: "Buyer GSTIN",
    className: "tabular-nums",
    cell: (r) => (
      <span className="grid">
        <span className="text-sm">{r.gstin}</span>
        <span className="text-xs text-muted-foreground">{r.buyer}</span>
      </span>
    ),
  },
  ...NOTE_COLUMNS,
];
const STATE_COLUMNS: Column<StateRate>[] = [
  {
    id: "place",
    header: "Place of supply",
    cell: (r) => text(place(r.place_of_supply, r.place_name)),
  },
  {
    id: "rate",
    header: "Rate",
    className: "text-right tabular-nums",
    cell: (r) => text(rate(r.rate_bp)),
  },
  {
    id: "taxable",
    header: "Taxable value",
    className: "text-right",
    cell: (r) => money(r.taxable_paise),
  },
  {
    id: "igst",
    header: "IGST",
    className: "text-right",
    cell: (r) => money(r.igst_paise),
  },
  {
    id: "cgst",
    header: "CGST",
    className: "text-right",
    cell: (r) => money(r.cgst_paise),
  },
  {
    id: "sgst",
    header: "SGST",
    className: "text-right",
    cell: (r) => money(r.sgst_paise),
  },
];
const HSN_COLUMNS: Column<HsnRow>[] = [
  {
    id: "hsn",
    header: "HSN",
    className: "tabular-nums",
    cell: (r) => (
      <span className="grid">
        <span className="text-sm">{r.hsn}</span>
        <span className="text-xs text-muted-foreground">{r.description}</span>
      </span>
    ),
  },
  {
    id: "qty",
    header: "Quantity",
    className: "text-right tabular-nums",
    cell: (r) => text(`${r.quantity} ${r.unit}`),
  },
  {
    id: "rate",
    header: "Rate",
    className: "text-right tabular-nums",
    cell: (r) => text(rate(r.rate_bp)),
  },
  {
    id: "value",
    header: "Total value",
    className: "text-right",
    cell: (r) => money(r.total_paise),
  },
  {
    id: "taxable",
    header: "Taxable value",
    className: "text-right",
    cell: (r) => money(r.taxable_paise),
  },
  {
    id: "igst",
    header: "IGST",
    className: "text-right",
    cell: (r) => money(r.igst_paise),
  },
  {
    id: "cgst",
    header: "CGST",
    className: "text-right",
    cell: (r) => money(r.cgst_paise),
  },
  {
    id: "sgst",
    header: "SGST",
    className: "text-right",
    cell: (r) => money(r.sgst_paise),
  },
];
type Doc = GstReturn["docs"][number];
const DOC_COLUMNS: Column<Doc>[] = [
  { id: "nature", header: "Document", cell: (r) => text(r.nature) },
  {
    id: "from",
    header: "From",
    className: "tabular-nums",
    cell: (r) => text(r.from),
  },
  {
    id: "to",
    header: "To",
    className: "tabular-nums",
    cell: (r) => text(r.to),
  },
  {
    id: "total",
    header: "Total",
    className: "text-right tabular-nums",
    cell: (r) => text(String(r.total)),
  },
  {
    id: "cancelled",
    header: "Cancelled",
    className: "text-right tabular-nums",
    cell: (r) => text(String(r.cancelled)),
  },
];
type Nil = GstReturn["nil"][number];
const NIL_COLUMNS: Column<Nil>[] = [
  { id: "kind", header: "Kind", cell: (r) => text(r.kind) },
  {
    id: "paise",
    header: "Value",
    className: "text-right",
    cell: (r) => money(r.paise),
  },
];
type Unregistered = GstReturn["gstr3b"]["unregistered"][number];
const UNREGISTERED_COLUMNS: Column<Unregistered>[] = [
  {
    id: "place",
    header: "Place of supply",
    cell: (r) => text(place(r.place_of_supply, r.place_name)),
  },
  {
    id: "taxable",
    header: "Taxable value",
    className: "text-right",
    cell: (r) => money(r.taxable_paise),
  },
  {
    id: "igst",
    header: "IGST",
    className: "text-right",
    cell: (r) => money(r.igst_paise),
  },
];

type PartProps<T> = {
  table: string;
  title: string;
  about: string;
  rows: T[];
  columns: Column<T>[];
  rowKey: (r: T) => string;
};

/** One table of the return: its number and name, what goes in it, and its rows or a plain "none". */
function Part<T>({ table, title, about, rows, columns, rowKey }: PartProps<T>) {
  return (
    <section className="grid gap-3" aria-label={title}>
      <div className="grid gap-1">
        <p className="tracking-label text-[0.62rem] uppercase text-muted-foreground">
          {table}
        </p>
        <h3 className="font-display text-lg text-foreground">{title}</h3>
        <p className="max-w-prose text-sm text-muted-foreground">{about}</p>
      </div>
      {rows.length === 0 ? (
        <p className="border border-dashed border-border px-4 py-3 text-sm text-muted-foreground">
          None this month.
        </p>
      ) : (
        <div className="border border-border">
          <EntityTable
            label={title}
            columns={columns}
            rows={rows}
            rowKey={rowKey}
            renderCard={cardOf(columns)}
          />
        </div>
      )}
    </section>
  );
}

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-baseline justify-between gap-4 border-b border-border py-2.5 last:border-b-0">
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="text-sm text-foreground tabular-nums">{value}</dd>
    </div>
  );
}

function Heading({ title, about }: { title: string; about: string }) {
  return (
    <div className="grid gap-1 border-t border-foreground pt-5">
      <h2 className="font-luxe text-2xl text-foreground">{title}</h2>
      <p className="max-w-prose text-sm text-muted-foreground">{about}</p>
    </div>
  );
}

/** Loading state that mirrors the page: four tiles, then a table. */
export function GstReturnsSkeleton() {
  return (
    <div aria-busy aria-label="Loading the month" className="grid gap-8">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <KpiTileSkeleton key={i} />
        ))}
      </div>
      <div className="border border-border">
        <EntityTableSkeleton columns={6} />
      </div>
    </div>
  );
}

function MonthReturn({ r }: { r: GstReturn }) {
  const t = r.gstr3b.taxable;
  const net = r.credit_notes > 0;
  const receipts = r.docs
    .filter((d) => d.nature === "Receipt voucher")
    .reduce((n, d) => n + d.total, 0);
  return (
    <div className="grid gap-10">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <KpiTile
          label="Invoices"
          icon={ReceiptText}
          value={String(r.invoices)}
          hint={
            net
              ? `Issued this month, and ${r.credit_notes} credit ${r.credit_notes === 1 ? "note" : "notes"}`
              : "Issued this month"
          }
        />
        <KpiTile
          label="Taxable value"
          icon={Scale}
          value={formatPaise(r.total.taxable_paise - r.credited.taxable_paise)}
          hint={net ? "Before GST, less credit notes" : "Before GST"}
        />
        <KpiTile
          label="GST on sales"
          icon={Landmark}
          value={formatPaise(tax(r.total) - tax(r.credited))}
          hint={net ? "Less credit notes" : "IGST, CGST and SGST"}
        />
        <KpiTile
          label="Receipts"
          icon={FileCheck2}
          value={String(receipts)}
          hint="Money received before packing"
        />
      </div>

      <div className="grid gap-6">
        <Heading
          title="GSTR-3B"
          about="The monthly summary you pay tax from, less this month's credit notes. Copy these figures into the same boxes on the GST portal."
        />
        <dl className="max-w-xl border border-border px-4">
          <Fact
            label="3.1(a) Taxable value"
            value={formatPaise(t.taxable_paise)}
          />
          <Fact
            label="3.1(a) Integrated tax"
            value={formatPaise(t.igst_paise)}
          />
          <Fact label="3.1(a) Central tax" value={formatPaise(t.cgst_paise)} />
          <Fact label="3.1(a) State tax" value={formatPaise(t.sgst_paise)} />
          <Fact
            label="3.1(c) Nil rated"
            value={formatPaise(r.gstr3b.nil_paise)}
          />
        </dl>
        <Part
          table="Table 3.2"
          title="Sales to unregistered buyers in other states"
          about="Already inside 3.1(a). The portal asks for them again by state, less their credit notes."
          rows={r.gstr3b.unregistered}
          columns={UNREGISTERED_COLUMNS}
          rowKey={(x) => x.place_of_supply}
        />
      </div>

      <div className="grid gap-8">
        <Heading
          title="GSTR-1"
          about="Every sale of the month, table by table. Download the files and import them in the GST offline tool, or type these rows on the portal."
        />
        <Part
          table="Table 4A"
          title="Business buyers"
          about="Invoices to buyers who gave a GSTIN, one row for each rate on an invoice."
          rows={r.b2b}
          columns={B2B_COLUMNS}
          rowKey={(x) => `${x.number}-${x.rate_bp}`}
        />
        <Part
          table="Table 5"
          title="Large sales to other states"
          about="Invoices over ₹1,00,000 to buyers without a GSTIN in another state."
          rows={r.b2cl}
          columns={INVOICE_COLUMNS}
          rowKey={(x) => `${x.number}-${x.rate_bp}`}
        />
        <Part
          table="Table 9B, registered"
          title="Credit notes to business buyers"
          about="Credit notes issued this month to buyers who gave a GSTIN, one row for each rate. Their invoices stay in the month they were issued."
          rows={r.cdnr}
          columns={CDNR_COLUMNS}
          rowKey={(x) => `${x.number}-${x.rate_bp}`}
        />
        <Part
          table="Table 9B, unregistered"
          title="Credit notes on large sales to other states"
          about="Credit notes issued this month against invoices from Table 5."
          rows={r.cdnur}
          columns={NOTE_COLUMNS}
          rowKey={(x) => `${x.number}-${x.rate_bp}`}
        />
        <Part
          table="Table 7"
          title="Other shopper sales"
          about="Everything else sold to shoppers, added up by state and rate, less this month's credit notes on them. A minus is a credit note on an earlier month's sale."
          rows={r.b2cs}
          columns={STATE_COLUMNS}
          rowKey={(x) => `${x.place_of_supply}-${x.rate_bp}`}
        />
        <Part
          table="Table 8"
          title="Nil rated sales"
          about="Sales at a 0% rate, less their credit notes."
          rows={r.nil}
          columns={NIL_COLUMNS}
          rowKey={(x) => x.kind}
        />
        <Part
          table="Table 12, B2B"
          title="HSN summary for business buyers"
          about="The same sales by HSN code and rate, less credit notes."
          rows={r.hsn_b2b}
          columns={HSN_COLUMNS}
          rowKey={(x) => `${x.hsn}-${x.rate_bp}-${x.unit}`}
        />
        <Part
          table="Table 12, B2C"
          title="HSN summary for shoppers"
          about="The same sales by HSN code and rate, less credit notes."
          rows={r.hsn_b2c}
          columns={HSN_COLUMNS}
          rowKey={(x) => `${x.hsn}-${x.rate_bp}-${x.unit}`}
        />
        <Part
          table="Table 13"
          title="Documents issued"
          about="Each number series used this month: invoices, credit notes, receipts for money paid before packing and refund vouchers."
          rows={r.docs}
          columns={DOC_COLUMNS}
          rowKey={(x) => `${x.nature}-${x.from}`}
        />
        <p className="max-w-prose text-sm text-muted-foreground">
          Table 11 stays empty: money paid for goods before they leave carries
          no GST, so nothing is due until the invoice.
        </p>
      </div>
    </div>
  );
}

/** GST returns: pick a month and copy or download what GSTR-1 and GSTR-3B ask for. */
export function GstReturnsView() {
  const id = useId();
  const months = recentMonths();
  const { params, go } = useListParams();
  const asked = params.get("month") ?? "";
  const month =
    MONTH.test(asked) && months.some((m) => m.value === asked)
      ? asked
      : months[0].value;
  const data = useGstReturn(month);
  const download = useDownloadGstReturn(month);

  return (
    <>
      <PageHeader
        title="GST returns"
        description="What GSTR-1 and GSTR-3B ask for, worked out from the month's invoices, credit notes, receipts and refund vouchers. Test orders never count."
        action={
          <div className="flex flex-wrap items-end gap-2">
            <MarkAllSeen tab="/invoices/gst-returns" />
            <div className="grid gap-1.5">
              <label
                htmlFor={`${id}-month`}
                className="text-xs text-muted-foreground"
              >
                Month
              </label>
              <PxSelect
                id={`${id}-month`}
                value={month}
                onChange={(v) => go({ month: v })}
                items={months}
                className="h-11 w-48 sm:h-9"
              />
            </div>
            <Button
              type="button"
              className={cn(BUTTON, "gap-2")}
              disabled={download.isPending || !data.data}
              onClick={() => download.mutate()}
            >
              <Download aria-hidden strokeWidth={1.5} className="size-4" />
              {download.isPending ? "Preparing" : "Download GSTR-1 files"}
            </Button>
          </div>
        }
      />
      {/* A return falling due (Blinking Dot) in a month not shown is named here; its own month carries the dot. */}
      <NewsElsewhere
        tab="/invoices/gst-returns"
        title="Due in another month"
        shown={[month]}
        onOpen={(m) => go({ month: m })}
      />
      {download.error ? (
        <p role="alert" className="mb-4 text-sm text-danger">
          {errorMessage(download.error)}
        </p>
      ) : null}
      {data.isPending ? (
        <GstReturnsSkeleton />
      ) : data.error ? (
        <div className="grid gap-3">
          <p role="alert" className="text-sm text-danger">
            {errorMessage(data.error)}
          </p>
          <Button
            variant="outline"
            className={cn(BUTTON, "w-fit")}
            onClick={() => void data.refetch()}
          >
            Try again
          </Button>
        </div>
      ) : (
        <div
          className={cn(
            "transition-opacity",
            data.isPlaceholderData && "opacity-60",
          )}
        >
          <NewsPart row={month} part="return">
            <MonthReturn r={data.data} />
          </NewsPart>
        </div>
      )}
    </>
  );
}

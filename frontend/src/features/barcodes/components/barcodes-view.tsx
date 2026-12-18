"use client";

import { Building2, CircleDashed, FileSpreadsheet, Globe, Layers, Replace, ScanBarcode, Sparkles, type LucideIcon } from "lucide-react";
import { createElement, useEffect, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { SwipeRow } from "@/components/shared/swipe-row";
import { DebouncedSearch } from "@/components/shared/debounced-search";
import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { IconWords } from "@/components/shared/icon-words";
import { type Column, EntityTable, EntityTableSkeleton } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination } from "@/components/shared/pagination";
import { Button } from "@/components/ui/button";
import { Tabs, TabsList, TabsTab } from "@/components/ui/tabs";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";
import { BARCODE_KIND_LABEL, groupedBarcode } from "@/lib/barcode";
import { formatDateIst } from "@/lib/format";

import { useBarcodes, useGiveInHouseToAll } from "../api/hooks";
import type { BarcodeRow } from "../api/schemas";
import { ImportSheetDialog } from "./import-sheet-dialog";
import { SizeBarcodeSheet } from "./size-barcode-sheet";

const TABS = [
  { value: "", label: "All", icon: Layers },
  { value: "none", label: "No barcode", icon: CircleDashed },
  { value: "inhouse", label: "In-house", icon: Building2 },
  { value: "gs1", label: "GS1", icon: Globe },
  { value: "replaced", label: "Replaced", icon: Replace },
] as const;
// The same icons beside a barcode's kind in the list (E10e): made here, or registered with GS1.
const KIND_ICONS: Record<string, LucideIcon> = { inhouse: Building2, gs1: Globe };
type Tab = (typeof TABS)[number]["value"];
const isTab = (v: string): v is Tab => TABS.some((t) => t.value === v);

const day = (s: string | null) => (s ? formatDateIst(new Date(s)) : "");

function Piece({ row }: { row: BarcodeRow }) {
  return (
    <span className="flex flex-col">
      <span className="text-sm font-medium text-foreground">{row.product_name}</span>
      <span className="text-sm text-muted-foreground">
        {row.size} · <span className="font-mono text-xs">{row.sku}</span>
      </span>
    </span>
  );
}

function Code({ row }: { row: BarcodeRow }) {
  if (!row.code) return <IconWords icon={CircleDashed} className="text-sm text-muted-foreground">No barcode yet</IconWords>;
  return (
    <span className="flex flex-col">
      <span className="font-mono text-sm tabular-nums text-foreground">{groupedBarcode(row.code)}</span>
      <IconWords icon={KIND_ICONS[row.kind] ?? ScanBarcode} className="text-xs text-muted-foreground">
        {BARCODE_KIND_LABEL[row.kind] ?? row.kind}
      </IconWords>
    </span>
  );
}

const SIZES: Column<BarcodeRow>[] = [
  { id: "piece", header: "Piece", cell: (r) => <Piece row={r} /> },
  { id: "code", header: "Barcode", cell: (r) => <Code row={r} /> },
  { id: "set", header: "Given", cell: (r) => <span className="text-sm text-muted-foreground">{r.code ? `${day(r.set_at)} by ${r.set_by}` : ""}</span> },
];

const RETIRED: Column<BarcodeRow>[] = [
  { id: "piece", header: "Piece", cell: (r) => <Piece row={r} /> },
  { id: "code", header: "Old barcode", cell: (r) => <Code row={r} /> },
  { id: "now", header: "Now", cell: (r) => <span className="font-mono text-sm tabular-nums text-foreground">{r.replaced_by ? groupedBarcode(r.replaced_by) : "None"}</span> },
  { id: "why", header: "Why", cell: (r) => <span className="text-sm text-muted-foreground">{`${r.reason} · ${day(r.retired_at)}`}</span> },
];

function RowCard({ row, replaced }: { row: BarcodeRow; replaced: boolean }) {
  return (
    <div className="grid gap-2">
      <Piece row={row} />
      <Code row={row} />
      {replaced ? <span className="text-sm text-muted-foreground">{`Now ${row.replaced_by ? groupedBarcode(row.replaced_by) : "none"} · ${row.reason}`}</span> : null}
    </div>
  );
}

/**
 * The Barcodes page (Phase 1): every size and its code, by tab, with a search. Tap a size to see its codes over time,
 * give it one, or (owners and admins) replace or retire it. In bulk: in-house codes for every size missing one, and a
 * GS1 sheet checked line by line before anything saves.
 */
export function BarcodesView() {
  const { params, page, size, go } = useListParams();
  const { can } = useSession();
  const tabParam = params.get("tab") ?? "";
  const tab: Tab = isTab(tabParam) ? tabParam : "";
  const q = params.get("q") ?? "";
  const query = new URLSearchParams({ page: String(page), size: String(size), ...(tab ? { tab } : {}), ...(q ? { q } : {}) }).toString();
  const { data, isPending, error, refetch } = useBarcodes(query);
  const [open, setOpen] = useState<BarcodeRow | null>(null);
  const [importing, setImporting] = useState(false);
  const [giving, setGiving] = useState(false);
  const [said, setSaid] = useState("");
  const giveAll = useGiveInHouseToAll();
  const canAssign = can("barcodes.assign");
  const missing = data?.counts.none ?? 0;
  const lastPage = Math.max(1, Math.ceil((data?.total ?? 0) / size));
  // Past the last page (an old link, or the last size on a page just changed): back to a page with rows. An empty page
  // answers no total, so it goes to the first page.
  useEffect(() => {
    if (data && data.items.length === 0 && page > 1) go({ page: data.total > 0 && lastPage > 1 ? String(lastPage) : "" });
  }, [data, page, lastPage, go]);
  const counts: Record<Tab, number | undefined> = { "": undefined, none: data?.counts.none, inhouse: data?.counts.inhouse, gs1: data?.counts.gs1, replaced: data?.counts.replaced };
  const replaced = tab === "replaced";

  return (
    <>
      <PageHeader
        title="Barcodes"
        description="Every size and its barcode. Tap a size to see its codes over time."
        action={
          <div className="flex flex-wrap gap-2">
            <Button type="button" variant="outline" className="h-11 sm:h-9" disabled={!canAssign} onClick={() => setImporting(true)}>
              <FileSpreadsheet aria-hidden strokeWidth={1.5} />
              Import GS1 sheet
            </Button>
            <Button type="button" className="h-11 sm:h-9" disabled={!canAssign || missing === 0 || giveAll.isPending} onClick={() => setGiving(true)}>
              <Sparkles aria-hidden strokeWidth={1.5} />
              {missing ? `Give in-house to ${missing}` : "Every size has one"}
            </Button>
          </div>
        }
      />
      {!canAssign ? <p className="-mt-4 mb-6 text-sm text-muted-foreground">Owners, admins, editors and operations add barcodes.</p> : null}
      {said ? (
        <p role="status" aria-live="polite" className="mb-5 border border-border bg-surface px-4 py-3 text-sm text-foreground">
          {said}
        </p>
      ) : null}
      <div className="mb-5 flex flex-col gap-3 lg:flex-row lg:items-end lg:justify-between">
        <SwipeRow watch={tab}>
          <Tabs value={tab} onValueChange={(v) => go({ tab: String(v), page: "" })}>
            <TabsList aria-label="Barcodes by kind">
              {TABS.map((t) => (
                <TabsTab key={t.value} value={t.value} className="gap-1.5">
                  {createElement(t.icon, { "aria-hidden": true, className: "size-3.5", strokeWidth: 1.5 })}
                  {t.label}
                  {counts[t.value] !== undefined ? <span className="ml-1.5 text-xs tabular-nums text-muted-foreground">{counts[t.value]}</span> : null}
                </TabsTab>
              ))}
            </TabsList>
          </Tabs>
        </SwipeRow>
        <DebouncedSearch value={q} onCommit={(v) => go({ q: v, page: "" })} label="Search by product, SKU or barcode" placeholder="Search product, SKU or barcode" className="lg:w-[22rem]" />
      </div>
      {error ? (
        <LoadFailed icon={ScanBarcode} title="The barcodes did not load" error={error} onRetry={() => void refetch()} />
      ) : isPending ? (
        <EntityTableSkeleton columns={3} />
      ) : data.total === 0 ? (
        <EmptyState
          icon={ScanBarcode}
          title={q ? "Nothing matches" : replaced ? "No barcode was replaced yet" : "Nothing here"}
          text={q ? "Try another product, SKU or barcode." : undefined}
          action={
            q ? (
              <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => go({ q: "", page: "" })}>
                Show every barcode
              </Button>
            ) : undefined
          }
        />
      ) : (
        <div>
          <EntityTable
            label="Barcodes"
            columns={replaced ? RETIRED : SIZES}
            rows={data.items}
            rowKey={(r) => (replaced ? r.code : r.variant_id)}
            renderCard={(r) => <RowCard row={r} replaced={replaced} />}
            onRowClick={(r) => setOpen(r)}
          />
          <Pagination page={page} size={size} total={data.total} onPageChange={(n) => go({ page: String(n) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
        </div>
      )}
      <SizeBarcodeSheet row={open} onClose={() => setOpen(null)} onDone={setSaid} />
      <ImportSheetDialog open={importing} onClose={() => setImporting(false)} onDone={setSaid} />
      <ConfirmDialog
        open={giving}
        onOpenChange={(o) => !giveAll.isPending && setGiving(o)}
        title={`Give in-house barcodes to ${missing} ${missing === 1 ? "size" : "sizes"}?`}
        description="Each size without a barcode gets a new in-house number. Archived products are left out. A barcode is kept for good once given."
        confirmLabel="Give barcodes"
        pendingLabel="Giving"
        pending={giveAll.isPending}
        onConfirm={() =>
          giveAll.mutate(undefined, {
            onSuccess: (r) => {
              setGiving(false);
              setSaid(`${r.given} ${r.given === 1 ? "size" : "sizes"} got an in-house barcode.${r.stopped ? ` ${r.stopped}` : ""}`);
            },
            onError: (e) => {
              setGiving(false);
              setSaid(errorMessage(e));
            },
          })
        }
      />
    </>
  );
}

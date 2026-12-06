"use client";

import { CircleCheck, CircleOff, Factory, List, Plus } from "lucide-react";
import { useEffect, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { DebouncedSearch } from "@/components/shared/debounced-search";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { EmptyState } from "@/components/shared/empty-state";
import { EntityTable, EntityTableSkeleton, type Column } from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { Pagination } from "@/components/shared/pagination";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { type VendorLine, useVendor, useVendors } from "../api/vendors";
import { BISBadge } from "./vendor-licences";
import { VendorSheet } from "./vendor-sheet";

const SHOW = [
  { value: "yes", label: "Active", icon: CircleCheck },
  { value: "no", label: "Switched off", icon: CircleOff },
  { value: "all", label: "All", icon: List },
] as const;

function NameCell({ r }: { r: VendorLine }) {
  return (
    <span className="grid">
      <span className="text-sm text-foreground">{r.name}</span>
      {r.makes ? <span className="text-xs text-muted-foreground">{r.makes}</span> : null}
    </span>
  );
}

const COLUMNS: Column<VendorLine>[] = [
  { id: "name", header: "Vendor", cell: (r) => <NameCell r={r} /> },
  { id: "gstin", header: "GSTIN", cell: (r) => <span className="font-mono text-xs tracking-wide">{r.gstin || <span className="font-sans text-muted-foreground">None</span>}</span> },
  { id: "phone", header: "Phone", cell: (r) => <span className="text-sm tabular-nums">{r.phone}</span> },
  {
    id: "state",
    header: "",
    className: "text-right",
    cell: (r) => (
      <span className="inline-flex flex-wrap justify-end gap-2">
        <BISBadge bis={r.bis} />
        {r.active ? null : <span className="text-xs text-muted-foreground">Switched off</span>}
      </span>
    ),
  },
];

/** A vendor on a phone: the whole card opens it. */
function VendorCard({ row, onOpen }: { row: VendorLine; onOpen: () => void }) {
  return (
    <button type="button" onClick={onOpen} className="grid w-full gap-1 text-left">
      <span className="flex items-baseline justify-between gap-3">
        <span className="truncate text-sm text-foreground">{row.name}</span>
        <span className="inline-flex shrink-0 items-center gap-2">
          <BISBadge bis={row.bis} />
          {row.active ? null : <span className="text-xs text-muted-foreground">Switched off</span>}
        </span>
      </span>
      <span className="text-xs text-muted-foreground">{[row.makes, row.gstin, row.phone].filter(Boolean).join(", ") || "No details yet"}</span>
    </button>
  );
}

/** The page while it loads, in the shape it will have. */
export function VendorsSkeleton() {
  return (
    <div aria-busy aria-label="Loading vendors" className="border border-border">
      <EntityTableSkeleton columns={COLUMNS.length} />
    </div>
  );
}

function OpeningSheet({ onClose }: { onClose: () => void }) {
  return (
    <DetailSheet open onOpenChange={(o) => !o && onClose()} title="Opening the vendor">
      <div aria-busy aria-label="Loading the vendor" className="grid gap-5 p-4 sm:p-5">
        {[0, 1, 2, 3, 4].map((i) => (
          <div key={i} className="grid gap-2">
            <Skeleton className="h-3 w-24" />
            <Skeleton className={cn("h-9", skeletonWidth(i))} />
          </div>
        ))}
      </div>
    </DetailSheet>
  );
}

/** A vendor opened from the list, a link or the search bar, read in full. */
function OpenVendor({ id, onClose, onOpen }: { id: string; onClose: () => void; onOpen: (id: string) => void }) {
  const v = useVendor(id);
  if (v.error) {
    return (
      <p role="alert" className="mt-4 flex flex-wrap items-center gap-x-3 text-sm text-danger">
        {errorMessage(v.error)}
        <Button type="button" variant="link" className="h-11 px-0 sm:h-9" onClick={onClose}>
          Back to the vendors
        </Button>
      </p>
    );
  }
  if (!v.data) return <OpeningSheet onClose={onClose} />;
  return <VendorSheet key={`${v.data.id}-${v.data.version}`} vendor={v.data} open onOpenChange={(o) => !o && onClose()} onOpenOther={onOpen} />;
}

/**
 * Vendors (Phase 11a): the people and companies NORAVÉ buys from or pays. Owners, admins and finance add and change
 * them; operations and every partner read them. Search, the filter, the page and the open vendor live in the address.
 */
export function VendorsView() {
  const { can } = useSession();
  const mayAdd = can("vendors.manage");
  const { params, page, size, go } = useListParams();
  const q = params.get("q") ?? "";
  const asked = params.get("show") ?? "";
  const show = SHOW.some((s) => s.value === asked) ? asked : "yes";
  const open = params.get("vendor");
  const list = useVendors({ q, active: show === "all" ? "" : show, page, size });
  const [making, setMaking] = useState(0);
  const setOpen = (id: string | null) => go({ vendor: id ?? "" });
  const data = list.data;
  const pastEnd = data !== undefined && !list.isPlaceholderData && data.items.length === 0 && data.total > 0 && page > 1;
  useEffect(() => {
    if (pastEnd) go({ page: "" });
  }, [pastEnd, go]);

  return (
    <>
      <PageHeader
        title="Vendors"
        description="The people and companies NORAVÉ buys from or pays. Pick one on an expense to see what was spent with them."
        action={
          mayAdd ? (
            <Button type="button" className="h-11 gap-2 sm:h-9" onClick={() => setMaking((n) => n + 1)}>
              <Plus aria-hidden strokeWidth={1.5} />
              New vendor
            </Button>
          ) : (
            <p className="max-w-56 text-xs text-muted-foreground">Owners, admins and finance add vendors.</p>
          )
        }
      />
      <ChoiceToggle label="Show" options={SHOW} value={show} onChange={(v) => go({ show: v === "yes" ? "" : v, page: "" })} className="mb-4 flex w-full sm:w-fit" itemClassName="grow whitespace-nowrap px-3 sm:px-4" />
      <DebouncedSearch value={q} onCommit={(v) => go({ q: v, page: "" })} label="Search vendors" placeholder="Name, GSTIN or what they make" className="mb-4 min-w-0 md:max-w-md" />
      {list.isPending || pastEnd ? (
        <VendorsSkeleton />
      ) : list.error ? (
        <div className="grid gap-3">
          <p role="alert" className="text-sm text-danger">
            {errorMessage(list.error)}
          </p>
          <Button variant="outline" className="h-11 w-fit sm:h-9" onClick={() => void list.refetch()}>
            Try again
          </Button>
        </div>
      ) : list.data.items.length === 0 ? (
        <div className="border border-border">
          <EmptyState
            icon={Factory}
            title={q || show !== "yes" ? "No vendor matches" : "No vendors yet"}
            text={q || show !== "yes" ? "Try other words, or show all." : mayAdd ? "Add the first with New vendor, or make one from a lead." : "Vendors appear here once an owner, admin or finance adds one."}
          />
        </div>
      ) : (
        <div className={cn("transition-opacity duration-150", list.isPlaceholderData && "opacity-60")}>
          <EntityTable label="Vendors" columns={COLUMNS} rows={list.data.items} rowKey={(r) => r.id} onRowClick={(r) => setOpen(r.id)} renderCard={(r) => <VendorCard row={r} onOpen={() => setOpen(r.id)} />} />
          <Pagination page={page} size={size} total={list.data.total} onPageChange={(p) => go({ page: String(p) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
        </div>
      )}
      {open ? <OpenVendor id={open} onClose={() => setOpen(null)} onOpen={setOpen} /> : null}
      {making > 0 ? (
        <VendorSheet key={`new-${making}`} vendor={null} open onOpenChange={(o) => !o && setMaking(0)} onOpenOther={(id) => { setMaking(0); setOpen(id); }} />
      ) : null}
    </>
  );
}

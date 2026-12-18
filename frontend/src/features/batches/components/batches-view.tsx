"use client";

import { MarkAllSeen, RowDot } from "@/features/news/components/news-bits";
import { Bookmark, Boxes, CalendarClock, PackageOpen } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { EmptyState, LoadFailed } from "@/components/shared/empty-state";
import { type Column, EntityTable, EntityTableSkeleton } from "@/components/shared/entity-table";
import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { PageHeader } from "@/components/shared/page-header";
import { buttonVariants } from "@/components/ui/button";
import { Pagination } from "@/components/shared/pagination";
import { useListParams } from "@/features/amazon/lib/use-list-params";
import { cn } from "@/lib/utils";

import { useBatches } from "../api/hooks";
import type { Batch } from "../api/schemas";
import { dayLabel } from "../lib/batch";
import { BatchStateBadge, DispatchClock, ReservedBar } from "./batch-parts";

const COLUMNS: Column<Batch>[] = [
  {
    id: "batch",
    header: "Batch",
    cell: (b) => (
      <span className="flex flex-col">
        <span className="flex items-center gap-2 text-sm font-medium text-foreground">
          {b.product_name}
          <RowDot tab="/batches" row={b.id} />
        </span>
        <span className="text-sm text-muted-foreground">{b.label}</span>
      </span>
    ),
  },
  { id: "state", header: "State", cell: (b) => <BatchStateBadge state={b.state} /> },
  { id: "reserved", header: "Reserved", cell: (b) => <ReservedBar batch={b} /> },
  { id: "closes", header: "Reservations close", cell: (b) => <span className="text-sm text-foreground">{dayLabel(b.closes_on)}</span> },
  { id: "dispatch", header: "Dispatch", cell: (b) => <DispatchClock batch={b} /> },
];

function BatchCard({ batch: b }: { batch: Batch }) {
  return (
    <div className="grid gap-3">
      <div className="flex items-start justify-between gap-3">
        <span className="flex flex-col">
          <span className="flex items-center gap-2 text-sm font-medium text-foreground">
            {b.product_name}
            <RowDot tab="/batches" row={b.id} />
          </span>
          <span className="text-sm text-muted-foreground">{b.label}</span>
        </span>
        <BatchStateBadge state={b.state} />
      </div>
      <ReservedBar batch={b} />
      <div className="flex flex-wrap items-start justify-between gap-3">
        <span className="text-sm text-muted-foreground">Closes {dayLabel(b.closes_on)}</span>
        <DispatchClock batch={b} />
      </div>
    </div>
  );
}

/** The figures at the top: batches open now, pieces reserved in batches still moving, and batches due soon. */
/**
 * Every pre-order batch, the ones still moving first: how many of its pieces are reserved, when reservations close
 * and the dispatch clock, red from 3 days before the date. A batch is planned from its product's page.
 */
export function BatchesView() {
  const router = useRouter();
  const { page, size, go } = useListParams();
  const { data, isPending, error, refetch } = useBatches("", page, size);
  const t = data?.totals ?? { open: 0, reserved: 0, due: 0 };
  // Past the last page (an old link): go to the last page instead of showing nothing.
  const lastPage = Math.max(1, Math.ceil((data?.total ?? 0) / size));
  useEffect(() => {
    if (data && data.items.length === 0 && data.total > 0 && page > lastPage) go({ page: lastPage > 1 ? String(lastPage) : "" });
  }, [data, page, lastPage, go]);
  return (
    <>
      <PageHeader title="Batches" description="Pre-order batches. Plan one from its product's page, under Batches." action={<MarkAllSeen tab="/batches" />} />
      <div className="flex flex-col gap-8">
        {/* Nothing loaded means no numbers: zeros here would read as a fact. */}
        {error && !data ? null : (
          <div className="grid gap-3 sm:grid-cols-3">
            {isPending ? (
              [0, 1, 2].map((i) => <KpiTileSkeleton key={i} />)
            ) : (
              <>
                <KpiTile label="Open now" icon={PackageOpen} value={String(t.open)} />
                <KpiTile label="Pieces reserved" icon={Bookmark} value={String(t.reserved)} hint="In batches not yet dispatched" />
                <KpiTile label="Due in 3 days or late" icon={CalendarClock} value={String(t.due)} />
              </>
            )}
          </div>
        )}
        {error ? (
          <LoadFailed icon={Boxes} title="The batches did not load" error={error} onRetry={() => void refetch()} />
        ) : isPending ? (
          <EntityTableSkeleton columns={COLUMNS.length} />
        ) : data.total === 0 ? (
          <EmptyState
            icon={Boxes}
            title="No batches yet"
            text="Open a product and plan its first batch under Batches."
            action={
              <Link href="/products" className={cn(buttonVariants({ variant: "outline" }), "h-11 px-4 sm:h-9")}>
                Open products
              </Link>
            }
          />
        ) : (
          <div>
            <EntityTable label="Batches" columns={COLUMNS} rows={data.items} rowKey={(b) => b.id} renderCard={(b) => <BatchCard batch={b} />} onRowClick={(b) => router.push(`/batches/${b.id}`)} />
            <Pagination page={page} size={size} total={data.total} onPageChange={(n) => go({ page: String(n) })} onSizeChange={(n) => go({ size: String(n), page: "" })} />
          </div>
        )}
      </div>
    </>
  );
}

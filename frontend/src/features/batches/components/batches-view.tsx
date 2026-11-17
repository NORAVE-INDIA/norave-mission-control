"use client";

import { Boxes } from "lucide-react";
import { useRouter } from "next/navigation";

import { EmptyState } from "@/components/shared/empty-state";
import { type Column, EntityTable, EntityTableSkeleton } from "@/components/shared/entity-table";
import { KpiTile, KpiTileSkeleton } from "@/components/shared/kpi-tile";
import { PageHeader } from "@/components/shared/page-header";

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
        <span className="text-sm font-medium text-foreground">{b.product_name}</span>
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
          <span className="text-sm font-medium text-foreground">{b.product_name}</span>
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
function totals(items: Batch[]) {
  const moving = items.filter((b) => b.state !== "dispatched" && b.state !== "called_off");
  return {
    open: items.filter((b) => b.state === "open").length,
    reserved: moving.reduce((n, b) => n + b.held, 0),
    due: moving.filter((b) => b.clock_red && b.state !== "planned").length,
  };
}

/**
 * Every pre-order batch, the ones still moving first: how many of its pieces are reserved, when reservations close
 * and the dispatch clock, red from 3 days before the date. A batch is planned from its product's page.
 */
export function BatchesView() {
  const router = useRouter();
  const { data, isPending, error } = useBatches();
  const t = totals(data?.items ?? []);
  return (
    <>
      <PageHeader title="Batches" description="Pre-order batches. Plan one from its product's page, under Batches." />
      <div className="flex flex-col gap-8">
        <div className="grid gap-3 sm:grid-cols-3">
          {isPending ? (
            [0, 1, 2].map((i) => <KpiTileSkeleton key={i} />)
          ) : (
            <>
              <KpiTile label="Open now" value={String(t.open)} />
              <KpiTile label="Pieces reserved" value={String(t.reserved)} hint="In batches not yet dispatched" />
              <KpiTile label="Due in 3 days or late" value={String(t.due)} />
            </>
          )}
        </div>
        {error ? (
          <p role="alert" className="text-sm text-danger">
            The batches could not load. Please try again.
          </p>
        ) : isPending ? (
          <EntityTableSkeleton columns={COLUMNS.length} />
        ) : data.items.length === 0 ? (
          <EmptyState icon={Boxes} title="No batches yet" text="Open a product and plan its first batch under Batches." />
        ) : (
          <EntityTable label="Batches" columns={COLUMNS} rows={data.items} rowKey={(b) => b.id} renderCard={(b) => <BatchCard batch={b} />} onRowClick={(b) => router.push(`/batches/${b.id}`)} />
        )}
      </div>
    </>
  );
}

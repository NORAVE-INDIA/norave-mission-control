"use client";

import { ShoppingBasket } from "lucide-react";

import { EmptyState } from "@/components/shared/empty-state";
import {
  type Column,
  EntityTable,
  EntityTableSkeleton,
} from "@/components/shared/entity-table";
import { PageHeader } from "@/components/shared/page-header";
import { formatStamp } from "@/lib/format";
import { formatPaise } from "@/lib/money";

import { useBagsLeft } from "../api/hooks";
import type { LeftBag } from "../api/schemas";
import { StatStrip } from "./stat-strip";

/** A bag's pieces in words: "2 × Ranch Hat (M), Classic Belt (32)". */
export function piecesText(b: LeftBag): string {
  return b.lines
    .map((l) => {
      const detail = [l.size, l.colour].filter(Boolean).join(", ");
      return `${l.quantity > 1 ? `${l.quantity} × ` : ""}${l.name}${detail ? ` (${detail})` : ""}`;
    })
    .join(", ");
}

/** Where the bag's last visit came from, in a few words. */
export function fromText(b: LeftBag): string {
  const text = [b.source, b.city, b.device].filter(Boolean).join(", ");
  return text ? text.charAt(0).toUpperCase() + text.slice(1) : "Not known";
}

const COLUMNS: Column<LeftBag>[] = [
  {
    id: "when",
    header: "Last changed",
    cell: (b) => (
      <span className="text-sm text-foreground">
        {formatStamp(b.updated_at)}
      </span>
    ),
  },
  {
    id: "pieces",
    header: "In the bag",
    cell: (b) => (
      <span className="text-sm text-foreground">{piecesText(b)}</span>
    ),
  },
  {
    id: "value",
    header: "Value today",
    cell: (b) => (
      <span className="text-sm tabular-nums text-foreground">
        {formatPaise(b.value_paise)}
      </span>
    ),
  },
  {
    id: "from",
    header: "Came from",
    cell: (b) => (
      <span className="text-sm text-muted-foreground">{fromText(b)}</span>
    ),
  },
];

/**
 * Bags left behind: bags with something in them that nobody has changed for a day. A bag belongs to a browser, not a
 * person, so there is nobody to write to yet; the screen shows what people wanted and where they came from.
 */
export function BagsLeftView() {
  const { data, isPending, error } = useBagsLeft();
  return (
    <>
      <PageHeader
        title="Bags left behind"
        description="Bags with something in them that nobody has changed for a day. Kept for 30 days."
      />
      <div className="flex flex-col gap-8">
        <StatStrip
          items={[
            { label: "Bags", value: data?.count },
            { label: "Pieces", value: data?.pieces },
            {
              label: "Value today",
              value: data?.value_paise,
              format: formatPaise,
            },
          ]}
        />
        {error ? (
          <p role="alert" className="text-sm text-danger">
            The bags could not load. Please try again.
          </p>
        ) : isPending ? (
          <EntityTableSkeleton columns={COLUMNS.length} />
        ) : data.bags.length === 0 ? (
          <EmptyState
            icon={ShoppingBasket}
            title="No bags left behind"
            text="When a shopper leaves pieces in their bag for a day, the bag shows here."
          />
        ) : (
          <div className="flex flex-col gap-3">
            <EntityTable
              label="Bags left behind"
              columns={COLUMNS}
              rows={data.bags}
              rowKey={(b) => b.id}
              renderCard={(b) => (
                <div className="grid gap-1.5">
                  <span className="text-sm text-foreground">
                    {piecesText(b)}
                  </span>
                  <span className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground">
                    <span className="tabular-nums">
                      {formatPaise(b.value_paise)}
                    </span>
                    <span>{formatStamp(b.updated_at)}</span>
                    <span>{fromText(b)}</span>
                  </span>
                </div>
              )}
            />
            {data.count > data.bags.length ? (
              <p className="text-sm text-muted-foreground">
                Showing the newest {data.bags.length} of {data.count} bags. The
                totals above count them all.
              </p>
            ) : null}
          </div>
        )}
      </div>
    </>
  );
}

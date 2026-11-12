"use client";

import { History } from "lucide-react";
import { memo, useState } from "react";

import { DetailSheet } from "@/components/shared/detail-sheet";
import { EmptyState } from "@/components/shared/empty-state";
import { Pagination } from "@/components/shared/pagination";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";
import { formatPaise } from "@/lib/money";

import type { PriceRow } from "../api/schemas";
import { usePriceHistory } from "../api/variant-hooks";

const SIZES = [10, 20, 50] as const;
const STATUS: Record<PriceRow["status"], string> = { scheduled: "Scheduled", current: "Current", ended: "Ended", cancelled: "Cancelled" };

/** "12 Nov 2026, 3:05 PM until 20 Nov 2026, 11:00 AM", or "from ... with no end". */
function windowText(r: PriceRow): string {
  const from = formatDateTime(new Date(r.starts_at));
  return r.ends_at ? `${from} until ${formatDateTime(new Date(r.ends_at))}` : `From ${from}, no end`;
}

const HistoryRow = memo(function HistoryRow({ row }: { row: PriceRow }) {
  return (
    <li className="flex flex-col gap-1.5 border-b border-border px-4 py-4 last:border-b-0 sm:px-5">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-sm font-medium text-foreground tabular-nums">{formatPaise(row.price_paise)}</span>
        <span className="text-xs text-muted-foreground tabular-nums">MRP {formatPaise(row.mrp_paise)}</span>
        <Badge variant="outline">{row.kind === "sale" ? "Sale" : "Regular"}</Badge>
        <Badge variant={row.status === "current" ? "default" : "outline"}>{STATUS[row.status]}</Badge>
      </div>
      <p className="text-xs text-muted-foreground">{windowText(row)}</p>
      <p className="text-xs text-muted-foreground">
        Set {formatDateTime(new Date(row.created_at))}
        {row.created_by_name ? ` by ${row.created_by_name}` : ""}
        {row.cancelled_at ? `. Cancelled ${formatDateTime(new Date(row.cancelled_at))}` : ""}
      </p>
      {row.note ? <p className="text-xs text-foreground">{row.note}</p> : null}
    </li>
  );
});

type Props = { variant: { id: string; label: string } | null; onClose: () => void };

/** Every price a variant has had, newest first. Nothing in it can be edited or deleted. */
export function PriceHistorySheet({ variant, onClose }: Props) {
  const [page, setPage] = useState(1);
  const [size, setSize] = useState<(typeof SIZES)[number]>(10);
  const history = usePriceHistory(variant?.id ?? null, page, size);
  const data = history.data;
  return (
    <DetailSheet open={variant !== null} onOpenChange={(o) => { if (!o) { onClose(); setPage(1); } }} title="Price history" description={variant?.label}>
      {history.isPending && variant ? (
        <div aria-busy aria-label="Loading" className="divide-y divide-border">
          {Array.from({ length: 5 }, (_, i) => (
            <div key={i} className="flex flex-col gap-2 px-5 py-4">
              <Skeleton className={`h-4 ${skeletonWidth(i)}`} />
              <Skeleton className={`h-3 ${skeletonWidth(i + 2)}`} />
            </div>
          ))}
        </div>
      ) : history.isError && !data ? (
        <EmptyState icon={History} title="The history did not load" text={errorMessage(history.error)} action={<Button variant="outline" className="h-11 px-4" onClick={() => void history.refetch()}>Try again</Button>} />
      ) : data && data.items.length === 0 ? (
        <EmptyState icon={History} title="No prices yet" text="Set a price and it will show here." />
      ) : data ? (
        <>
          <ul aria-label="Price history">
            {data.items.map((r) => (
              <HistoryRow key={r.id} row={r} />
            ))}
          </ul>
          <Pagination page={page} size={size} total={data.total} sizes={SIZES} onPageChange={setPage} onSizeChange={(s) => { setSize(s); setPage(1); }} />
        </>
      ) : null}
    </DetailSheet>
  );
}

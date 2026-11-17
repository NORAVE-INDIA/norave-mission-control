"use client";

import { ListChecks } from "lucide-react";
import { memo, useState } from "react";

import { DetailSheet } from "@/components/shared/detail-sheet";
import { EmptyState } from "@/components/shared/empty-state";
import { Pagination } from "@/components/shared/pagination";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";
import { cn } from "@/lib/utils";

import type { Movement } from "../api/schemas";
import { useMovements } from "../api/variant-hooks";

const SIZES = [10, 20, 50] as const;
export const REASON_WORD: Record<Movement["reason"], string> = { sale: "Sale", restock: "Restock", return: "Return", adjustment: "Adjustment" };

/** +20 or -3, with a real minus sign word for screen readers. */
export function signed(delta: number): string {
  return delta > 0 ? `+${delta}` : String(delta);
}

const MovementRow = memo(function MovementRow({ m }: { m: Movement }) {
  return (
    <li className="flex flex-col gap-1 border-b border-border px-4 py-4 last:border-b-0 sm:px-5">
      <div className="flex items-center justify-between gap-3">
        <span className="text-sm font-medium text-foreground">{REASON_WORD[m.reason]}</span>
        <span className={cn("text-sm font-medium tabular-nums", m.delta < 0 ? "text-danger" : "text-foreground")} aria-label={`${m.delta < 0 ? "minus" : "plus"} ${Math.abs(m.delta)}`}>
          {signed(m.delta)}
        </span>
      </div>
      <p className="text-xs text-muted-foreground">
        {formatDateTime(new Date(m.created_at))} by {m.actor}
      </p>
      {m.note ? <p className="text-xs text-foreground">{m.note}</p> : null}
      {m.order_id ? <p className="text-xs text-muted-foreground">Order {m.order_id}</p> : null}
    </li>
  );
});

type Props = { variant: { id: string; label: string } | null; onClose: () => void };

/** The log of every stock change for one variant, newest first. */
export function MovementsSheet({ variant, onClose }: Props) {
  const [page, setPage] = useState(1);
  const [size, setSize] = useState<(typeof SIZES)[number]>(10);
  const log = useMovements(variant?.id ?? null, page, size);
  const data = log.data;
  return (
    <DetailSheet open={variant !== null} onOpenChange={(o) => { if (!o) { onClose(); setPage(1); } }} title="Stock changes" description={variant?.label}>
      {log.isPending && variant ? (
        <div aria-busy aria-label="Loading" className="divide-y divide-border">
          {Array.from({ length: 6 }, (_, i) => (
            <div key={i} className="flex flex-col gap-2 px-5 py-4">
              <Skeleton className={`h-4 ${skeletonWidth(i)}`} />
              <Skeleton className={`h-3 ${skeletonWidth(i + 3)}`} />
            </div>
          ))}
        </div>
      ) : log.isError && !data ? (
        <EmptyState icon={ListChecks} title="The log did not load" text={errorMessage(log.error)} action={<Button variant="outline" className="h-11 px-4" onClick={() => void log.refetch()}>Try again</Button>} />
      ) : data && data.items.length === 0 ? (
        <EmptyState icon={ListChecks} title="No stock changes yet" text="Adding, removing and selling stock will show here." />
      ) : data ? (
        <>
          <p className="border-b border-border px-4 py-3 text-sm text-muted-foreground tabular-nums sm:px-5">
            On hand {data.stock_on_hand}, in carts {data.reserved}, available {data.available}.
          </p>
          <ul aria-label="Stock changes">
            {data.items.map((m) => (
              <MovementRow key={m.id} m={m} />
            ))}
          </ul>
          <Pagination page={page} size={size} total={data.total} sizes={SIZES} onPageChange={setPage} onSizeChange={(s) => { setSize(s); setPage(1); }} />
        </>
      ) : null}
    </DetailSheet>
  );
}

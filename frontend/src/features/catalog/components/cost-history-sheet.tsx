"use client";

import { History } from "lucide-react";
import { memo } from "react";

import { dayLabel } from "@/components/shared/date-field";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { EmptyState } from "@/components/shared/empty-state";
import { Badge } from "@/components/ui/badge";
import { formatDateTime } from "@/lib/format";
import { formatPaise } from "@/lib/money";

import type { CostRow } from "../api/costs";

function state(r: CostRow): string {
  if (r.replaced_at) return "Corrected";
  return r.ends_on ? "Ended" : "Current";
}

const HistoryRow = memo(function HistoryRow({ row }: { row: CostRow }) {
  const label = state(row);
  return (
    <li className="flex flex-col gap-1.5 border-b border-border px-4 py-4 last:border-b-0 sm:px-5">
      <div className="flex flex-wrap items-center gap-2">
        <span className={row.replaced_at ? "text-sm text-muted-foreground tabular-nums line-through" : "text-sm font-medium text-foreground tabular-nums"}>{formatPaise(row.cost_paise)}</span>
        <Badge variant={label === "Current" ? "default" : "outline"}>{label}</Badge>
        {row.vendor_name ? <span className="text-xs text-muted-foreground">{row.vendor_name}</span> : null}
      </div>
      <p className="text-xs text-muted-foreground">{row.ends_on ? `From ${dayLabel(row.starts_on)} until ${dayLabel(row.ends_on)}` : `From ${dayLabel(row.starts_on)}`}</p>
      <p className="text-xs text-muted-foreground">
        Set {formatDateTime(new Date(row.created_at))}
        {row.created_by_name ? ` by ${row.created_by_name}` : ""}
        {row.replaced_at ? `. Corrected ${formatDateTime(new Date(row.replaced_at))}` : ""}
      </p>
      {row.note ? <p className="text-xs text-foreground">{row.note}</p> : null}
    </li>
  );
});

type Props = { size: { label: string; rows: CostRow[] } | null; onClose: () => void };

/** Every purchase cost a size has had, newest first. Nothing in it can be edited or deleted. */
export function CostHistorySheet({ size, onClose }: Props) {
  return (
    <DetailSheet open={size !== null} onOpenChange={(o) => !o && onClose()} title="Purchase cost history" description={size?.label}>
      {size && size.rows.length === 0 ? (
        <EmptyState icon={History} title="No costs yet" text="Set a purchase cost and it will show here." />
      ) : size ? (
        <ul aria-label="Purchase cost history">
          {size.rows.map((r) => (
            <HistoryRow key={r.id} row={r} />
          ))}
        </ul>
      ) : null}
    </DetailSheet>
  );
}

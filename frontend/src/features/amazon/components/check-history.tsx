"use client";

import { memo } from "react";

import { formatStamp } from "@/lib/format";
import { cn } from "@/lib/utils";

import type { AmazonHistoryRow } from "../api/schemas";
import { sizesText, sourceText } from "../lib/text";

/** A short code for a check, like a commit hash. */
export function shortCode(id: string): string {
  return id.replace(/-/g, "").slice(-7);
}

const Entry = memo(function Entry({ row, current, onPick }: { row: AmazonHistoryRow; current: boolean; onPick: (id: string) => void }) {
  return (
    <li>
      <button
        type="button"
        onClick={() => onPick(row.check_id)}
        aria-current={current ? "true" : undefined}
        className={cn(
          "grid min-h-11 w-full gap-0.5 border-l-2 px-3 py-2 text-left hover:bg-surface focus-visible:outline-2 focus-visible:outline-ring",
          current ? "border-foreground bg-surface" : "border-border",
        )}
      >
        <span className="flex flex-wrap items-baseline gap-2 text-sm">
          <code className="font-mono text-xs text-muted-foreground">{shortCode(row.check_id)}</code>
          <span className="text-foreground">{formatStamp(row.created_at)}</span>
        </span>
        <span className={cn("text-xs", row.differing_sizes + row.missing_sizes > 0 ? "text-danger" : "text-success")}>{sizesText(row.differing_sizes, row.missing_sizes)}</span>
        <span className="text-xs wrap-anywhere text-muted-foreground">
          {sourceText(row)}
          {row.created_by_name ? `, by ${row.created_by_name}` : ""}
        </span>
      </button>
    </li>
  );
});

/** Every check of this product, newest first, like a git log. Picking one shows what it found then. */
export function CheckHistory({ rows, current, onPick }: { rows: AmazonHistoryRow[]; current: string; onPick: (id: string) => void }) {
  return (
    <nav aria-label="Checks of this product">
      <h2 className="mb-2 text-xs tracking-label text-muted-foreground uppercase">History</h2>
      <ol className="grid gap-1">
        {rows.map((r) => (
          <Entry key={r.check_id} row={r} current={r.check_id === current} onPick={onPick} />
        ))}
      </ol>
    </nav>
  );
}

"use client";

import { Minus, Plus } from "lucide-react";
import { memo } from "react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

import type { AmazonLine, AmazonSize } from "../api/schemas";
import { StateBadge } from "./state-badge";

const SIDE = { store: "NORAVE store", amazon: "Amazon" } as const;

function Cell({ value, side, differs }: { value?: string | null; side: "store" | "amazon"; differs: boolean }) {
  const Icon = side === "store" ? Minus : Plus;
  return (
    <span className={cn("flex min-w-0 items-start gap-1.5 text-sm break-words", differs && (side === "store" ? "text-danger" : "text-success"))}>
      <span className="sr-only">{SIDE[side]}: </span>
      <span aria-hidden className="text-[0.62rem] tracking-label text-muted-foreground uppercase sm:hidden">{side === "store" ? "Store" : "Amazon"}</span>
      {value == null ? (
        <span className="text-muted-foreground italic">Not in this source</span>
      ) : (
        <>
          {differs ? <Icon aria-hidden className="mt-0.5 size-3.5 shrink-0" /> : null}
          <span className="min-w-0">{value}</span>
        </>
      )}
    </span>
  );
}

const Row = memo(function Row({ line }: { line: AmazonLine }) {
  return (
    <div
      className={cn(
        "grid grid-cols-2 gap-x-4 gap-y-1 border-b border-border px-4 py-3 last:border-b-0 sm:grid-cols-[minmax(0,12rem)_minmax(0,1fr)_minmax(0,1fr)] sm:px-5",
        line.differs && "bg-danger/5",
      )}
    >
      <span className="col-span-2 text-xs text-muted-foreground sm:col-span-1 sm:text-sm">
        {line.label}
        {line.differs ? <span className="sr-only"> differs</span> : null}
        {!line.counts ? <span className="ml-1 text-xs">(shown, not compared)</span> : null}
      </span>
      <Cell value={line.store} side="store" differs={line.differs} />
      <Cell value={line.amazon} side="amazon" differs={line.differs} />
    </div>
  );
});

/** One size with the store and Amazon side by side, like a diff: the store's value marked minus, Amazon's plus. */
export const SizeCompare = memo(function SizeCompare({ size, canEdit, onEditSku }: { size: AmazonSize; canEdit: boolean; onEditSku: (s: AmazonSize) => void }) {
  return (
    <section aria-label={`Size ${size.size_label}`} className="border border-border">
      <header className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-4 py-3 sm:px-5">
        <div className="flex min-w-0 flex-col gap-1">
          <h3 className="text-sm font-medium text-foreground">Size {size.size_label}</h3>
          <p className="text-xs text-muted-foreground wrap-anywhere">
            SKU {size.sku}. Amazon SKU {size.amazon_sku || "same as ours"}.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <StateBadge state={size.state} />
          {canEdit && size.variant_id ? (
            <Button variant="outline" className="h-11 px-3 sm:h-8" onClick={() => onEditSku(size)}>
              Amazon SKU
            </Button>
          ) : null}
        </div>
      </header>
      {size.state === "not_on_amazon" ? (
        <p className="px-4 py-3 text-sm text-muted-foreground sm:px-5">
          Amazon has no listing with the SKU {size.amazon_sku || size.sku}. If this size is listed under another SKU, set its Amazon SKU.
        </p>
      ) : (
        <div>
          <div aria-hidden className="hidden grid-cols-[minmax(0,12rem)_minmax(0,1fr)_minmax(0,1fr)] gap-x-4 border-b border-border bg-surface px-5 py-2 text-xs tracking-label text-muted-foreground uppercase sm:grid">
            <span>Field</span>
            <span>NORAVE store</span>
            <span>Amazon</span>
          </div>
          {size.lines.map((l) => (
            <Row key={l.key} line={l} />
          ))}
        </div>
      )}
    </section>
  );
});

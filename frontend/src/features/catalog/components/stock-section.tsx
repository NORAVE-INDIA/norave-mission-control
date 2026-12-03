"use client";

import { motion, useReducedMotion } from "motion/react";
import { memo, useMemo, useState } from "react";

import { RollingNumber } from "@/components/shared/rolling-number";
import { StockBadge } from "@/components/shared/stock-badge";
import { Button } from "@/components/ui/button";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { duration, ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

import type { Product, Variant } from "../api/schemas";
import { EditorSection } from "./editor-section";
import { MovementsSheet } from "./movements-sheet";
import { StockAdjuster } from "./stock-adjuster";
import { variantName } from "./variant-row";

type Props = { product: Product; /** The person has stock.adjust. */ canAdjust: boolean };

const LABEL = "tracking-label text-[0.65rem] uppercase text-muted-foreground";
const adjustId = (id: string) => `stock-adjust-${id}`;

/** How much can be sold on a thin bar, against this product's fullest size, with a mark where low stock starts. */
function StockLevel({ v, top }: { v: Variant; top: number }) {
  // More held in carts than on hand can make this negative; the bar never draws backwards.
  const filled = Math.max(0, Math.min(1, v.available / top));
  const mark = Math.min(100, (v.low_stock_threshold / top) * 100);
  return (
    <div role="meter" aria-label={`${v.available} available, low at ${v.low_stock_threshold}`} aria-valuemin={0} aria-valuemax={top} aria-valuenow={Math.round(filled * top)} className="relative h-1 w-full bg-muted">
      <div className={cn("absolute inset-0 origin-left transition-transform duration-300 ease-out motion-reduce:transition-none", v.stock_state === "ok" ? "bg-foreground" : "bg-danger")} style={{ transform: `scaleX(${filled})` }} />
      {v.low_stock_threshold > 0 ? <span aria-hidden className="absolute -top-1 h-3 w-px bg-muted-foreground" style={{ left: `${mark}%` }} /> : null}
    </div>
  );
}

type RowProps = { v: Variant; top: number; canAct: boolean; open: boolean; onAdjust: (id: string) => void; onMoves: (v: Variant) => void };

/** One size: its name, how many are on hand as the big number, the level bar and the counts, then Adjust and Movements. */
const StockRow = memo(function StockRow({ v, top, canAct, open, onAdjust, onMoves }: RowProps) {
  return (
    <div className={cn("grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-5 gap-y-3 px-4 py-4 transition-colors duration-150 sm:px-5 lg:grid-cols-[minmax(0,1fr)_5.5rem_minmax(0,1.5fr)_auto]", open && "bg-surface")}>
      <div className="min-w-0">
        <p className="truncate text-sm font-medium text-foreground">{variantName(v)}</p>
        <p className="truncate font-mono text-xs text-muted-foreground">{v.sku}</p>
      </div>
      <div className="flex flex-col items-end gap-0.5 lg:items-start">
        <span className={LABEL}>On hand</span>
        <RollingNumber value={v.stock_on_hand} className="font-display text-3xl leading-none text-foreground" />
      </div>
      <div className="col-span-2 flex min-w-0 flex-col gap-2 lg:col-span-1">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <StockBadge state={v.stock_state} />
          <span className="text-xs text-muted-foreground tabular-nums">
            {v.available} available, {v.reserved} in carts
          </span>
        </div>
        <StockLevel v={v} top={top} />
        <span className="text-xs text-muted-foreground tabular-nums">Low at {v.low_stock_threshold}</span>
      </div>
      <div className="col-span-2 flex flex-wrap gap-2 lg:col-span-1 lg:justify-end">
        {canAct ? (
          <Button type="button" id={`${adjustId(v.id)}-button`} variant={open ? "outline" : "default"} aria-expanded={open} aria-controls={adjustId(v.id)} className="h-11 px-3 sm:h-9" onClick={() => onAdjust(v.id)}>
            Adjust
          </Button>
        ) : null}
        <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" onClick={() => onMoves(v)}>
          Movements
        </Button>
      </div>
    </div>
  );
});

/** Stock per size: on hand, in carts, available and the low stock mark. Adjust opens in place under its row, so what is there now stays in view. Works even when the product is no longer a draft. */
export const StockSection = memo(function StockSection({ product, canAdjust }: Props) {
  const [adjusting, setAdjusting] = useState<string | null>(null);
  const [moves, setMoves] = useState<{ id: string; label: string } | null>(null);
  const [notice, showNotice] = useTransientMessage(6000);
  const reduce = useReducedMotion();
  const variants = useMemo(() => product.variants.filter((v) => v.status === "active"), [product.variants]);
  const allZero = variants.length > 0 && variants.every((v) => v.stock_on_hand === 0);
  const canAct = canAdjust && !product.deleted_at;
  // Every bar is drawn against the same length, so sizes can be compared by eye.
  const top = Math.max(1, ...variants.map((v) => Math.max(v.available, v.low_stock_threshold * 2)));
  const toggle = (id: string) => setAdjusting((now) => (now === id ? null : id));
  const onMoves = (v: Variant) => setMoves({ id: v.id, label: `${variantName(v)} (${v.sku})` });
  const close = () => {
    const id = adjusting;
    setAdjusting(null);
    // Focus goes back to the button that opened it, so the keyboard keeps its place.
    if (id) requestAnimationFrame(() => document.getElementById(`${adjustId(id)}-button`)?.focus());
  };

  return (
    <EditorSection id="stock" title="Stock" description="How many you have. Stock is live, so changes here count straight away.">
      <div className="grid gap-3">
        {allZero ? <p role="status" className="border border-danger px-4 py-3 text-sm text-danger">Nothing is in stock. Shoppers will see this product as sold out once it is published.</p> : null}
        <p role="status" aria-live="polite" className={notice ? "border border-border bg-surface px-4 py-3 text-sm text-foreground" : "sr-only"}>
          {notice}
        </p>
        {variants.length === 0 ? (
          <p className="py-4 text-sm text-muted-foreground">Create variants first. Stock belongs to variants.</p>
        ) : (
          <ul aria-label="Stock by variant" className="divide-y divide-border border border-border">
            {variants.map((v) => (
              <li key={v.id}>
                <StockRow v={v} top={top} canAct={canAct} open={adjusting === v.id} onAdjust={toggle} onMoves={onMoves} />
                {/* Only the open row carries motion. It unfolds; closing is at once. */}
                {canAct && adjusting === v.id ? (
                  <motion.div id={adjustId(v.id)} className="overflow-hidden" initial={reduce ? false : { height: 0, opacity: 0 }} animate={{ height: "auto", opacity: 1 }} transition={{ duration: duration.menu, ease }}>
                    <StockAdjuster productId={product.id} variant={v} onClose={close} onDone={showNotice} />
                  </motion.div>
                ) : null}
              </li>
            ))}
          </ul>
        )}
        {!canAdjust ? <p className="text-xs text-muted-foreground">Only owners, admins and operations change stock.</p> : null}
      </div>
      <MovementsSheet variant={moves} onClose={() => setMoves(null)} />
    </EditorSection>
  );
});

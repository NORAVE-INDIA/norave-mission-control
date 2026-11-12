"use client";

import { memo, useMemo, useState } from "react";

import { EntityTable, type Column } from "@/components/shared/entity-table";
import { StockBadge } from "@/components/shared/stock-badge";
import { Button } from "@/components/ui/button";
import { useTransientMessage } from "@/hooks/use-transient-message";

import type { Product, Variant } from "../api/schemas";
import { AdjustStockDialog } from "./adjust-stock-dialog";
import { EditorSection } from "./editor-section";
import { MovementsSheet } from "./movements-sheet";
import { variantName } from "./variant-row";

type Props = { product: Product; /** The person has stock.adjust. */ canAdjust: boolean };

type ActionsProps = { v: Variant; canAdjust: boolean; onAdjust: (v: Variant) => void; onMoves: (v: Variant) => void };

const Actions = memo(function Actions({ v, canAdjust, onAdjust, onMoves }: ActionsProps) {
  return (
    <div className="flex flex-wrap gap-2">
      {canAdjust ? (
        <Button type="button" className="h-11 px-3 sm:h-9" onClick={() => onAdjust(v)}>
          Adjust
        </Button>
      ) : null}
      <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" onClick={() => onMoves(v)}>
        Movements
      </Button>
    </div>
  );
});

const num = (n: number) => <span className="text-sm text-foreground tabular-nums">{n}</span>;

/** Stock per variant: on hand, held in carts, available, the low stock number and a badge. Adjusting works even when the product is no longer a draft. */
export const StockSection = memo(function StockSection({ product, canAdjust }: Props) {
  const [adjusting, setAdjusting] = useState<Variant | null>(null);
  const [moves, setMoves] = useState<{ id: string; label: string } | null>(null);
  const [notice, showNotice] = useTransientMessage(6000);
  const variants = useMemo(() => product.variants.filter((v) => v.status === "active"), [product.variants]);
  const allZero = variants.length > 0 && variants.every((v) => v.stock_on_hand === 0);
  const canAct = canAdjust && !product.deleted_at;

  const columns = useMemo<Column<Variant>[]>(() => {
    const onAdjust = (v: Variant) => setAdjusting(v);
    const onMoves = (v: Variant) => setMoves({ id: v.id, label: `${variantName(v)} (${v.sku})` });
    return [
      { id: "variant", header: "Variant", cell: (v) => <div><p className="text-sm font-medium text-foreground">{variantName(v)}</p><p className="font-mono text-xs text-muted-foreground">{v.sku}</p></div> },
      { id: "hand", header: "On hand", cell: (v) => num(v.stock_on_hand) },
      { id: "held", header: "In carts", cell: (v) => num(v.reserved) },
      { id: "available", header: "Available", cell: (v) => num(v.available) },
      { id: "threshold", header: "Low at", cell: (v) => num(v.low_stock_threshold) },
      { id: "state", header: "State", cell: (v) => <StockBadge state={v.stock_state} /> },
      { id: "actions", header: "Actions", cell: (v) => <Actions v={v} canAdjust={canAct} onAdjust={onAdjust} onMoves={onMoves} /> },
    ];
  }, [canAct]);

  const cards = (v: Variant) => (
    <div className="flex flex-col gap-2">
      <div className="flex items-start justify-between gap-3">
        <div>
          <p className="text-sm font-medium text-foreground">{variantName(v)}</p>
          <p className="font-mono text-xs text-muted-foreground">{v.sku}</p>
        </div>
        <StockBadge state={v.stock_state} />
      </div>
      <p className="text-xs text-muted-foreground tabular-nums">
        {v.stock_on_hand} on hand, {v.reserved} in carts, {v.available} available. Low at {v.low_stock_threshold}.
      </p>
      <Actions v={v} canAdjust={canAct} onAdjust={setAdjusting} onMoves={(x) => setMoves({ id: x.id, label: `${variantName(x)} (${x.sku})` })} />
    </div>
  );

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
          <div className="border border-border">
            <EntityTable label="Stock by variant" columns={columns} rows={variants} rowKey={(v) => v.id} renderCard={cards} />
          </div>
        )}
        {!canAdjust ? <p className="text-xs text-muted-foreground">Only owners, admins and operations change stock.</p> : null}
      </div>
      <AdjustStockDialog productId={product.id} variant={adjusting} onClose={() => setAdjusting(null)} onDone={showNotice} />
      <MovementsSheet variant={moves} onClose={() => setMoves(null)} />
    </EditorSection>
  );
});

"use client";

import { memo, useId, useState } from "react";

import { CopyButton } from "@/components/shared/copy-button";
import { StockBadge, leftText } from "@/components/shared/stock-badge";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";

import type { Variant } from "../api/schemas";
import { BarcodeCell } from "./barcode-cell";

export const THRESHOLD_MAX = 10000;

export function variantName(v: Pick<Variant, "size" | "colour" | "sku">): string {
  return [v.size, v.colour].filter(Boolean).join(" ") || "Single variant";
}

type ThresholdProps = { variant: Variant; disabled: boolean; onSave: (id: string, value: number) => Promise<unknown> };

/** The low stock number. Saves when the box loses focus, and only when it changed and is a whole number from 0 to 10000. */
const ThresholdInput = memo(function ThresholdInput({ variant, disabled, onSave }: ThresholdProps) {
  const id = useId();
  const [text, setText] = useState(String(variant.low_stock_threshold));
  const [seen, setSeen] = useState(variant.low_stock_threshold);
  const [error, setError] = useState<string | null>(null);
  if (seen !== variant.low_stock_threshold) {
    setSeen(variant.low_stock_threshold);
    setText(String(variant.low_stock_threshold));
  }
  const commit = () => {
    const n = /^\d+$/.test(text.trim()) ? Number(text.trim()) : NaN;
    if (!(n >= 0 && n <= THRESHOLD_MAX)) {
      setError("Use a whole number from 0 to 10,000.");
      return;
    }
    setError(null);
    if (n === variant.low_stock_threshold) return;
    onSave(variant.id, n).catch((e: unknown) => {
      setError(errorMessage(e));
      setText(String(variant.low_stock_threshold));
    });
  };
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="text-xs text-muted-foreground">
        Low stock at
      </label>
      <Input id={id} inputMode="numeric" value={text} disabled={disabled} aria-invalid={error ? true : undefined} aria-describedby={error ? `${id}-error` : undefined} onChange={(e) => setText(e.target.value)} onBlur={commit} onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()} className="h-11 w-24 text-base tabular-nums sm:h-9 sm:text-sm" />
      {error ? (
        <p id={`${id}-error`} role="alert" className="text-xs text-danger">
          {error}
        </p>
      ) : null}
    </div>
  );
});

type RowProps = {
  variant: Variant;
  /** The product, for the barcode's save. */
  productId: string;
  /** The person may give this size a barcode (barcodes.assign, product not in the trash). Separate from disabled, since
   * operations give barcodes without editing products, and a live product takes one too. */
  canBarcode: boolean;
  disabled: boolean;
  onThreshold: (id: string, value: number) => Promise<unknown>;
  onStatus: (id: string, status: "active" | "archived") => void;
  problem?: string;
};

/** One variant: SKU with copy, size and colour, low stock number, stock, price, Archive or Restore, and its barcode. */
export const VariantRow = memo(function VariantRow({ variant: v, productId, canBarcode, disabled, onThreshold, onStatus, problem }: RowProps) {
  const archived = v.status === "archived";
  const left = leftText(v.stock_state, v.available);
  return (
    <div className="grid gap-x-4 gap-y-3 sm:grid-cols-2 lg:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_auto_minmax(0,1fr)_auto] lg:items-center">
      <div className="flex min-w-0 flex-col gap-0.5">
        <p className="text-sm font-medium text-foreground">{variantName(v)}</p>
        <div className="flex items-center gap-1">
          <code className="truncate font-mono text-xs text-muted-foreground">{v.sku}</code>
          <CopyButton value={v.sku} label="Copy" variant="ghost" className="h-9 shrink-0 px-2 text-xs" />
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <StockBadge state={v.stock_state} />
        <span className="text-xs text-muted-foreground tabular-nums">{left || `${v.available} available`}</span>
        {archived ? <Badge variant="outline">Archived</Badge> : null}
      </div>
      {archived ? <span className="text-xs text-muted-foreground">Threshold {v.low_stock_threshold}</span> : <ThresholdInput variant={v} disabled={disabled} onSave={onThreshold} />}
      <p className="text-sm text-foreground tabular-nums">{v.price ? formatPaise(v.price.price_paise) : <span className="text-muted-foreground">No price yet</span>}</p>
      <div>
        <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={disabled} onClick={() => onStatus(v.id, archived ? "active" : "archived")}>
          {archived ? "Restore" : "Archive"}
        </Button>
      </div>
      <div className="sm:col-span-2 lg:col-span-5">
        <BarcodeCell productId={productId} variant={v} canGive={canBarcode} />
        {v.labels_printed > 0 ? (
          <p className="mt-1 text-xs text-muted-foreground">
            {v.labels_printed} {v.labels_printed === 1 ? "label" : "labels"} printed
          </p>
        ) : null}
      </div>
      {problem ? (
        <p role="alert" className="text-xs text-danger sm:col-span-2 lg:col-span-5">
          {problem}
        </p>
      ) : null}
    </div>
  );
});

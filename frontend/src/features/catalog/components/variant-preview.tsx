"use client";

import { memo } from "react";

import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";

import { comboKey, skuProblem, typedSku, type Combo } from "../lib/sku";

export type PreviewRowData = { combo: Combo; sku: string; /** A problem the server sent about this SKU. */ serverError?: string; /** An archived variant with this size and colour that comes back, keeping its own SKU. */ restore?: boolean };

type RowProps = { row: PreviewRowData; others: readonly string[]; disabled: boolean; onSku: (key: string, sku: string) => void };

const PreviewRow = memo(function PreviewRow({ row, others, disabled, onSku }: RowProps) {
  const key = comboKey(row.combo);
  const problem = row.restore ? null : (row.serverError ?? skuProblem(row.sku, others));
  const errorId = `sku-${key.replace(/\W/g, "_")}-error`;
  return (
    <li className="grid grid-cols-2 gap-x-3 gap-y-1.5 border-b border-border px-3 py-3 last:border-b-0 sm:grid-cols-[5rem_8rem_1fr] sm:items-start">
      <span className="text-sm text-foreground">
        <span className="text-xs text-muted-foreground sm:hidden">Size </span>
        {row.combo.size || <span className="text-muted-foreground">None</span>}
      </span>
      <span className="text-sm text-foreground">
        <span className="text-xs text-muted-foreground sm:hidden">Colour </span>
        {row.combo.colour || <span className="text-muted-foreground">None</span>}
      </span>
      <div className="col-span-2 flex flex-col gap-1 sm:col-span-1">
        <Input
          aria-label={`SKU for ${[row.combo.size, row.combo.colour].filter(Boolean).join(" ") || "the product"}`}
          value={row.sku}
          disabled={disabled || row.restore}
          autoComplete="off"
          aria-invalid={problem ? true : undefined}
          aria-describedby={problem ? errorId : undefined}
          onChange={(e) => onSku(key, typedSku(e.target.value))}
          className={cn("h-11 font-mono text-base uppercase sm:h-9 sm:text-sm")}
        />
        {row.restore ? <p className="text-xs text-muted-foreground">Was archived. It comes back with this SKU.</p> : null}
        {problem ? (
          <p id={errorId} role="alert" className="text-xs text-danger">
            {problem}
          </p>
        ) : null}
      </div>
    </li>
  );
});

type Props = { rows: readonly PreviewRowData[]; /** SKUs this product already has, archived ones too. */ used: readonly string[]; disabled: boolean; onSku: (key: string, sku: string) => void };

/** The variants that will be made, each with its SKU to edit. Problems show as you type. */
export function VariantPreview({ rows, used, disabled, onSku }: Props) {
  return (
    <div className="border border-border">
      <div className="hidden grid-cols-[5rem_8rem_1fr] gap-x-3 border-b border-border px-3 py-2 text-[0.65rem] font-medium tracking-label text-muted-foreground uppercase sm:grid">
        <span>Size</span>
        <span>Colour</span>
        <span>SKU</span>
      </div>
      <ul aria-label="Variants to create">
        {rows.map((r) => (
          <PreviewRow key={comboKey(r.combo)} row={r} others={[...used, ...rows.filter((x) => x !== r).map((x) => x.sku)]} disabled={disabled} onSku={onSku} />
        ))}
      </ul>
    </div>
  );
}

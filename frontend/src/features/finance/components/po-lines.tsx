"use client";

import { Factory, ListPlus, X } from "lucide-react";
import { memo } from "react";

import { PriceInput } from "@/components/shared/price-input";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { formatPaise } from "@/lib/money";

import type { POSize } from "../api/purchase-orders";

/** One size on the order as typed: pieces as text (so it can be empty while typing), price in paise. */
export type DraftLine = { variant_id: string; quantity: string; price: number | null };

export function sizeName(z: { product_name: string; size: string; colour: string }): string {
  const size = [z.size, z.colour].filter(Boolean).join(" ");
  return size ? `${z.product_name}, ${size}` : z.product_name;
}

/** Pieces typed as a whole number from 1, or 0 when it is not one. */
export function piecesOf(text: string): number {
  return /^\d{1,5}$/.test(text.trim()) ? Number(text.trim()) : 0;
}

type LineProps = {
  line: DraftLine;
  size: POSize | undefined;
  index: number;
  error?: string;
  prices: boolean;
  disabled: boolean;
  onChange: (index: number, next: DraftLine) => void;
  onRemove: (index: number) => void;
};

const LineRow = memo(function LineRow({ line, size, index, error, prices, disabled, onChange, onRemove }: LineProps) {
  const name = size ? sizeName(size) : "A size no longer offered";
  const id = `po-line-${index}`;
  return (
    <li className="grid gap-2 border-b border-border py-3 last:border-b-0">
      <div className="flex items-start justify-between gap-3">
        <span className="grid min-w-0">
          <span className="truncate text-sm text-foreground">{name}</span>
          <span className="font-mono text-xs text-muted-foreground">{size?.sku ?? ""}</span>
        </span>
        <Button type="button" variant="ghost" className="size-11 shrink-0 p-0 sm:size-9" aria-label={`Take ${name} off the order`} disabled={disabled} onClick={() => onRemove(index)}>
          <X aria-hidden strokeWidth={1.5} />
        </Button>
      </div>
      <div className={prices ? "grid grid-cols-2 gap-3" : "grid gap-3"}>
        <label className="grid content-start gap-1 text-xs text-muted-foreground" htmlFor={`${id}-qty`}>
          Pieces
          <Input
            id={`${id}-qty`}
            inputMode="numeric"
            value={line.quantity}
            maxLength={5}
            disabled={disabled}
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? `${id}-error` : undefined}
            onChange={(e) => onChange(index, { ...line, quantity: e.target.value.replace(/[^\d]/g, "") })}
            className="h-11 tabular-nums sm:h-9"
          />
        </label>
        {prices ? (
          <label className="grid content-start gap-1 text-xs text-muted-foreground" htmlFor={`${id}-price`}>
            Price a piece, before GST
            <PriceInput id={`${id}-price`} value={line.price} disabled={disabled} onChange={(v) => onChange(index, { ...line, price: v })} className="h-11 sm:h-9" />
          </label>
        ) : null}
      </div>
      {error ? (
        <p id={`${id}-error`} className="text-xs text-danger">
          {error}
        </p>
      ) : null}
    </li>
  );
});

type Props = {
  lines: DraftLine[];
  sizes: POSize[];
  /** The batch's product: only its sizes are offered. Empty for any. */
  product: string;
  errors: Record<string, string>;
  prices: boolean;
  disabled: boolean;
  /** Adds lines. Changing and taking one off come by index, steady across renders, so typing redraws only its row. */
  onLines: (lines: DraftLine[]) => void;
  onChangeLine: (index: number, next: DraftLine) => void;
  onRemoveLine: (index: number) => void;
  /** The maker chosen: the sizes it made before can go on in one tap (E8c). */
  maker?: { id: string; name: string };
};

/**
 * The sizes on a purchase order (12a): add one from the list (or every size of the batch's product), type its pieces
 * and price a piece, take one off. A new line starts at the size's last PO price, else its purchase cost.
 */
export function POLines({ lines, sizes, product, errors, prices, disabled, onLines, onChangeLine, onRemoveLine, maker }: Props) {
  const byId = new Map(sizes.map((z) => [z.variant_id, z]));
  const taken = new Set(lines.map((l) => l.variant_id));
  const offered = sizes.filter((z) => z.orderable && !taken.has(z.variant_id) && (!product || z.product_id === product));
  const lineOf = (z: POSize): DraftLine => ({ variant_id: z.variant_id, quantity: "", price: z.start_price_paise });
  const made = maker ? offered.filter((z) => z.cost_vendor_id === maker.id) : [];
  const pieces = lines.reduce((n, l) => n + piecesOf(l.quantity), 0);
  const value = lines.reduce((n, l) => n + piecesOf(l.quantity) * (l.price ?? 0), 0);

  return (
    <div className="grid gap-3">
      <div className="flex items-baseline justify-between gap-3">
        <p className="text-sm">Sizes</p>
        <p className="text-xs text-muted-foreground tabular-nums">
          {pieces} {pieces === 1 ? "piece" : "pieces"}
          {prices && value > 0 ? `, ${formatPaise(value)} before GST` : ""}
        </p>
      </div>
      {lines.length > 0 ? (
        <ul aria-label="Sizes on the order">
          {lines.map((l, i) => (
            <LineRow key={l.variant_id} line={l} size={byId.get(l.variant_id)} index={i} error={errors[`lines.${i}`]} prices={prices} disabled={disabled} onChange={onChangeLine} onRemove={onRemoveLine} />
          ))}
        </ul>
      ) : null}
      {errors.lines ? (
        <p role="alert" className="text-xs text-danger">
          {errors.lines}
        </p>
      ) : null}
      <div className="flex flex-wrap items-end gap-2">
        <PxSelect
          label="Add a size"
          value=""
          onChange={(v) => {
            const z = byId.get(v);
            if (z) onLines([...lines, lineOf(z)]);
          }}
          placeholder={offered.length > 0 ? "Choose a size" : "Every size is on the order"}
          items={offered.map((z) => ({ value: z.variant_id, label: sizeName(z), description: z.sku }))}
          disabled={disabled || offered.length === 0}
          className="h-11 min-w-0 grow sm:h-9"
        />
        {maker && made.length > 0 && !(product && made.length === offered.length) ? (
          <Button type="button" variant="outline" className="h-11 gap-2 sm:h-9" disabled={disabled} onClick={() => onLines([...lines, ...made.map(lineOf)])}>
            <Factory aria-hidden strokeWidth={1.5} />
            {made.length === 1 ? `Add the size ${maker.name} made` : `Add the ${made.length} sizes ${maker.name} made`}
          </Button>
        ) : null}
        {product && offered.length > 0 ? (
          <Button type="button" variant="outline" className="h-11 gap-2 sm:h-9" disabled={disabled} onClick={() => onLines([...lines, ...offered.map(lineOf)])}>
            <ListPlus aria-hidden strokeWidth={1.5} />
            Add every size
          </Button>
        ) : null}
      </div>
    </div>
  );
}

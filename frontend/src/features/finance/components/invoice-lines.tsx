"use client";

import { PackagePlus, Plus, Trash2 } from "lucide-react";
import { memo, useId, useState } from "react";

import { PriceInput } from "@/components/shared/price-input";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { RATES, UNITS, type LineInput, type LineTax, type ProductSize } from "../api/invoices";
import { BUTTON } from "@/components/shared/form-bits";
import { ProductPicker } from "./product-picker";

export function emptyLine(): LineInput {
  return { product_id: null, variant_id: null, sku: "", description: "", hsn: "", quantity: 1, unit: "NOS", price_paise: 0, discount_paise: 0, rate_bp: 500, over_rate_bp: null, band_limit_paise: null };
}

export function lineFromProduct(p: ProductSize): LineInput {
  return {
    product_id: p.product_id, variant_id: p.variant_id, sku: p.sku, description: p.description, hsn: p.hsn, quantity: 1, unit: p.unit,
    price_paise: p.price_paise, discount_paise: 0, rate_bp: p.rate_bp ?? 500, over_rate_bp: p.over_rate_bp, band_limit_paise: p.band_limit_paise,
  };
}

function Note({ id, error, children }: { id: string; error?: string; children?: React.ReactNode }) {
  return (
    <p id={id} className={cn("text-xs", error ? "text-danger" : "text-muted-foreground")}>
      {error || children || "\u00a0"}
    </p>
  );
}

type RowProps = {
  index: number;
  line: LineInput;
  tax: LineTax | undefined;
  errors: Record<string, string>;
  disabled: boolean;
  onChange: (index: number, patch: Partial<LineInput>) => void;
  onRemove: (index: number) => void;
};

/** One line: what was sold, its HSN code, how many, the price with GST, any discount and the rate. */
const LineRow = memo(function LineRow({ index, line, tax, errors, disabled, onChange, onRemove }: RowProps) {
  const id = useId();
  const err = (f: string) => errors[`lines.${index}.${f}`];
  const set = (patch: Partial<LineInput>) => onChange(index, patch);
  const band = line.over_rate_bp !== null && line.band_limit_paise !== null;
  return (
    <li className="grid gap-3 border border-border p-3 sm:p-4">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs tracking-[0.2em] text-muted-foreground uppercase">Line {index + 1}</span>
        <Button type="button" variant="ghost" size="icon" className="size-11 sm:size-9" disabled={disabled} aria-label={`Remove line ${index + 1}`} onClick={() => onRemove(index)}>
          <Trash2 aria-hidden strokeWidth={1.5} className="size-4" />
        </Button>
      </div>
      <div className="grid gap-3 sm:grid-cols-[1fr_12rem]">
        <div className="grid min-w-0 content-start gap-1.5">
          <Label htmlFor={`${id}-d`}>What was sold</Label>
          <Input id={`${id}-d`} value={line.description} maxLength={200} disabled={disabled} aria-invalid={!!err("description")} aria-describedby={`${id}-dn`} onChange={(e) => set({ description: e.target.value })} className="h-11 sm:h-9" />
          <Note id={`${id}-dn`} error={err("description")} />
        </div>
        <div className="grid min-w-0 content-start gap-1.5">
          <Label htmlFor={`${id}-s`}>SKU</Label>
          <Input id={`${id}-s`} value={line.sku} maxLength={40} disabled={disabled} aria-invalid={!!err("sku")} aria-describedby={`${id}-sn`} onChange={(e) => set({ sku: e.target.value.toUpperCase() })} className="h-11 sm:h-9" />
          <Note id={`${id}-sn`} error={err("sku")}>
            Optional
          </Note>
        </div>
      </div>
      <div className="grid grid-cols-2 gap-3 md:grid-cols-6">
        <div className="grid min-w-0 content-start gap-1.5">
          <Label htmlFor={`${id}-h`}>HSN</Label>
          <Input id={`${id}-h`} value={line.hsn} maxLength={8} inputMode="numeric" disabled={disabled} aria-invalid={!!err("hsn")} aria-describedby={`${id}-hn`} onChange={(e) => set({ hsn: e.target.value.replace(/\D/g, "") })} className="h-11 sm:h-9" />
          <Note id={`${id}-hn`} error={err("hsn")} />
        </div>
        <div className="grid min-w-0 content-start gap-1.5">
          <Label htmlFor={`${id}-q`}>Quantity</Label>
          <Input
            id={`${id}-q`}
            value={line.quantity === 0 ? "" : String(line.quantity)}
            inputMode="numeric"
            maxLength={5}
            disabled={disabled}
            aria-invalid={!!err("quantity")}
            aria-describedby={`${id}-qn`}
            onChange={(e) => set({ quantity: Number(e.target.value.replace(/\D/g, "")) || 0 })}
            className="h-11 sm:h-9"
          />
          <Note id={`${id}-qn`} error={err("quantity")} />
        </div>
        <div className="grid min-w-0 content-start gap-1.5">
          <Label htmlFor={`${id}-u`}>Unit</Label>
          <PxSelect id={`${id}-u`} value={line.unit} onChange={(v) => set({ unit: v })} items={UNITS} disabled={disabled} invalid={!!err("unit")} className="h-11 w-full sm:h-9" />
          <Note id={`${id}-un`} error={err("unit")} />
        </div>
        <div className="grid min-w-0 content-start gap-1.5">
          <Label htmlFor={`${id}-p`}>Price each</Label>
          <PriceInput id={`${id}-p`} value={line.price_paise || null} onChange={(p) => set({ price_paise: p ?? 0 })} disabled={disabled} aria-invalid={!!err("price_paise")} className="h-11 sm:h-9" />
          <Note id={`${id}-pn`} error={err("price_paise")} />
        </div>
        <div className="grid min-w-0 content-start gap-1.5">
          <Label htmlFor={`${id}-x`}>Line discount</Label>
          <PriceInput id={`${id}-x`} value={line.discount_paise || null} onChange={(p) => set({ discount_paise: p ?? 0 })} disabled={disabled} aria-invalid={!!err("discount_paise")} className="h-11 sm:h-9" />
          <Note id={`${id}-xn`} error={err("discount_paise")} />
        </div>
        <div className="grid min-w-0 content-start gap-1.5">
          <Label htmlFor={`${id}-r`}>GST rate</Label>
          <PxSelect id={`${id}-r`} value={String(line.rate_bp)} onChange={(v) => set({ rate_bp: Number(v) })} items={RATES} disabled={disabled} invalid={!!err("rate_bp")} className="h-11 w-full sm:h-9" />
          <Note id={`${id}-rn`} error={err("rate_bp")}>
            {band ? `${(line.over_rate_bp ?? 0) / 100}% over ${formatPaise(line.band_limit_paise ?? 0)}` : null}
          </Note>
        </div>
      </div>
      <p className="text-xs text-muted-foreground tabular-nums" aria-live="polite">
        {tax
          ? `Taxable ${formatPaise(tax.taxable_paise)}, GST ${tax.rate_bp / 100}% ${formatPaise(tax.cgst_paise + tax.sgst_paise + tax.igst_paise)}, line ${formatPaise(tax.gross_paise)}`
          : "The tax shows once the line is filled in."}
      </p>
    </li>
  );
});

type Props = {
  lines: LineInput[];
  taxes: (LineTax | undefined)[] | undefined;
  errors: Record<string, string>;
  disabled: boolean;
  onChange: (lines: LineInput[]) => void;
};

/** The invoice lines, typed in or picked from the products. */
export function InvoiceLines({ lines, taxes, errors, disabled, onChange }: Props) {
  const [picking, setPicking] = useState(false);
  const change = (i: number, patch: Partial<LineInput>) => onChange(lines.map((l, j) => (j === i ? { ...l, ...patch } : l)));
  const remove = (i: number) => onChange(lines.filter((_, j) => j !== i));
  return (
    <div className="grid gap-3">
      {lines.length > 0 ? (
        <ol className="grid gap-3" aria-label="Invoice lines">
          {lines.map((l, i) => (
            <LineRow key={i} index={i} line={l} tax={taxes?.[i]} errors={errors} disabled={disabled} onChange={change} onRemove={remove} />
          ))}
        </ol>
      ) : (
        <p className="border border-dashed border-border px-4 py-6 text-center text-sm text-muted-foreground">No lines yet. Add a product or type a line.</p>
      )}
      {errors.lines ? (
        <p role="alert" className="text-sm text-danger">
          {errors.lines}
        </p>
      ) : null}
      <div className="flex flex-wrap gap-2">
        <Button type="button" className={cn(BUTTON, "gap-2")} disabled={disabled || lines.length >= 100} onClick={() => setPicking(true)}>
          <PackagePlus aria-hidden strokeWidth={1.5} className="size-4" />
          Add from products
        </Button>
        <Button type="button" variant="outline" className={cn(BUTTON, "gap-2")} disabled={disabled || lines.length >= 100} onClick={() => onChange([...lines, emptyLine()])}>
          <Plus aria-hidden strokeWidth={1.5} className="size-4" />
          Type a line
        </Button>
      </div>
      <ProductPicker open={picking} onOpenChange={setPicking} onPick={(p) => onChange([...lines, lineFromProduct(p)])} />
    </div>
  );
}

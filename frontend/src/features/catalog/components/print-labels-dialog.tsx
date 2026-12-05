"use client";

import { Barcode, FileText, Minus, Plus, Printer, ScanBarcode, ScanLine, Tag } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { memo, useId, useState } from "react";

import { BarcodeScanner } from "@/components/shared/barcode-scanner";
import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { FormModal } from "@/components/shared/form-modal";
import { RollingNumber } from "@/components/shared/rolling-number";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { errorMessage } from "@/lib/api/client";
import { ease } from "@/lib/motion";
import { cn } from "@/lib/utils";

import type { Variant } from "../api/schemas";
import { type LabelSheet, type LabelShow, usePrintLabels } from "../api/variant-hooks";
import { MAX_COPIES, MAX_STICKERS, STICKERS_PER_A4, checkSticker, clampCopies, rememberLabelChoice, rememberedLabelChoice, sheetsFor, startCopies, type PrintedSize } from "../lib/labels";
import { StickerPreview } from "./sticker-preview";
import { variantName } from "./variant-row";

const SHOWS = [
  { value: "full", label: "Full label", icon: Tag, description: "Brand, piece, MRP, barcode and SKU" },
  { value: "code", label: "Barcode and SKU", icon: Barcode, description: "For shelves and boxes, no price" },
  { value: "bars", label: "Barcode only", icon: ScanLine, description: "The bars and their digits" },
] as const;

const SHEETS = [
  { value: "a4", label: "A4 sticker sheet", icon: FileText, description: "65 stickers a sheet, on any office printer" },
  { value: "roll", label: "Label printer", icon: Printer, description: "One sticker at a time, from a roll" },
] as const;

type Props = { productId: string; productName: string; variants: Variant[]; open: boolean; onClose: () => void };

/**
 * Print barcode labels (S17c): each size with a barcode, with one sticker per piece on hand to start, on an A4 sheet
 * or a label printer. After printing, scanning one sticker checks it reads back as the right size before they go on.
 */
export function PrintLabelsDialog({ productId, productName, variants, open, onClose }: Props) {
  const print = usePrintLabels(productId);
  const reduce = useReducedMotion();
  const ready = variants.filter((v) => v.status === "active" && v.barcode);
  const waiting = variants.filter((v) => v.status === "active" && !v.barcode);
  const [copies, setCopies] = useState<Record<string, number>>(() => Object.fromEntries(ready.map((v) => [v.id, startCopies(v.stock_on_hand)])));
  // Opens on the sheet and layout this device printed last.
  const [saved] = useState(rememberedLabelChoice);
  const [sheet, setSheet] = useState<LabelSheet>(saved.sheet);
  const [show, setShow] = useState<LabelShow>(saved.show);
  const startId = useId();
  // What is typed stays as typed until the box is left, so it can be cleared and typed again.
  const [startText, setStartText] = useState("1");
  const startAt = Math.min(STICKERS_PER_A4, Math.max(1, Math.round(Number(startText)) || 1));
  const [problem, setProblem] = useState<string | null>(null);
  const [printed, setPrinted] = useState<PrintedSize[]>([]);
  const [checking, setChecking] = useState(false);
  const [check, setCheck] = useState<{ ok: boolean; said: string } | null>(null);

  const chosen = ready.filter((v) => (copies[v.id] ?? 0) > 0);
  const total = chosen.reduce((n, v) => n + (copies[v.id] ?? 0), 0);
  const sheets = sheet === "a4" ? sheetsFor(total, startAt) : total;
  // The full label shows the MRP, so a size without one is named before printing, with the way round it.
  const noMrp = show === "full" ? chosen.filter((v) => !v.price?.mrp_paise) : [];

  const onPrint = () => {
    setProblem(null);
    setCheck(null);
    print.mutate(
      { sheet, show, skip: sheet === "a4" ? startAt - 1 : 0, sizes: chosen.map((v) => ({ variant_id: v.id, copies: copies[v.id] ?? 0 })) },
      {
        onSuccess: () => {
          rememberLabelChoice({ sheet, show });
          setPrinted(chosen.map((v) => ({ name: variantName(v), code: v.barcode?.code ?? "" })));
        },
        onError: (e) => setProblem(errorMessage(e)),
      },
    );
  };

  return (
    <FormModal
      open={open}
      onOpenChange={(o) => !o && onClose()}
      title="Print barcode labels"
      description="Choose what each sticker shows and what it prints on. Every print is written down on the size."
      submitLabel={printed.length > 0 ? "Print again" : "Print labels"}
      savingLabel="Preparing"
      pending={print.isPending}
      submitDisabled={total === 0 || total > MAX_STICKERS || noMrp.length > 0}
      error={problem}
      onSubmit={onPrint}
    >
      {ready.length === 0 ? (
        <p className="text-sm text-muted-foreground">No size has a barcode yet. Give the sizes barcodes first, then print their labels.</p>
      ) : (
        <ul className="grid divide-y divide-border border border-border">
          {ready.map((v) => (
            <CopiesRow key={v.id} variant={v} copies={copies[v.id] ?? 0} disabled={print.isPending} onChange={(n) => setCopies((c) => ({ ...c, [v.id]: clampCopies(n) }))} />
          ))}
        </ul>
      )}
      {waiting.length > 0 ? (
        <p className="text-xs text-muted-foreground">
          {waiting.map(variantName).join(", ")} {waiting.length === 1 ? "has" : "have"} no barcode yet, so {waiting.length === 1 ? "it is" : "they are"} left out.
        </p>
      ) : null}
      {chosen[0] ? (
        <StickerPreview
          product={productName}
          size={variantName(chosen[0])}
          sku={chosen[0].sku}
          code={chosen[0].barcode?.code ?? ""}
          mrpPaise={chosen[0].price?.mrp_paise ?? null}
          show={show}
          roll={sheet === "roll"}
        />
      ) : null}
      <ChoiceToggle label="Each sticker shows" options={SHOWS} value={show} onChange={setShow} disabled={print.isPending} className="grid-cols-1 sm:grid-cols-3" />
      <ChoiceToggle label="Print on" options={SHEETS} value={sheet} onChange={setSheet} disabled={print.isPending} />
      {sheet === "a4" ? (
        <div className="grid gap-1.5 text-sm">
          <label htmlFor={startId} className="text-foreground">
            Start at sticker
          </label>
          <Input
            id={startId}
            aria-describedby={`${startId}-hint`}
            type="number"
            inputMode="numeric"
            min={1}
            max={STICKERS_PER_A4}
            value={startText}
            disabled={print.isPending}
            className="h-11 w-24 sm:h-9"
            onChange={(e) => setStartText(e.target.value)}
            onBlur={() => setStartText(String(startAt))}
          />
          <span id={`${startId}-hint`} className="text-xs text-muted-foreground">
            Used some stickers on this sheet already? Start after them, counting across, then down.
          </span>
        </div>
      ) : null}
      <p className="flex items-baseline gap-1.5 text-sm text-foreground" aria-live="polite">
        <RollingNumber value={total} className="font-display text-2xl" />
        <span>{total === 1 ? "label" : "labels"}</span>
        <span className="text-muted-foreground">{sheet === "a4" ? `on ${sheets} ${sheets === 1 ? "sheet" : "sheets"}` : "from the roll"}</span>
      </p>
      {total > MAX_STICKERS ? <p className="text-xs text-danger">Print up to {MAX_STICKERS} labels at a time.</p> : null}
      {noMrp.length > 0 ? (
        <p className="text-xs text-danger">
          {noMrp.map(variantName).join(", ")} {noMrp.length === 1 ? "has" : "have"} no MRP yet. Set the price first, or print the barcode and SKU only.
        </p>
      ) : null}
      <AnimatePresence initial={false}>
        {printed.length > 0 ? (
          <motion.div
            key="check"
            initial={{ opacity: 0, y: reduce ? 0 : 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0 }}
            transition={{ duration: 0.22, ease }}
            className="grid gap-2 border border-border bg-surface px-4 py-3"
          >
            <p className="flex items-start gap-2 text-sm text-foreground">
              <Printer aria-hidden className="mt-0.5 size-4 shrink-0" strokeWidth={1.5} />
              The labels are downloaded. Print them, then scan one sticker to check it reads right before they go on.
            </p>
            <Button type="button" variant="outline" className="h-11 w-fit px-3 sm:h-9" onClick={() => setChecking(true)}>
              <ScanBarcode aria-hidden strokeWidth={1.5} />
              Scan a printed sticker
            </Button>
            {check ? (
              <p role="status" className={cn("text-sm", check.ok ? "text-foreground" : "text-danger")}>
                {check.said}
              </p>
            ) : null}
          </motion.div>
        ) : null}
      </AnimatePresence>
      <BarcodeScanner
        open={checking}
        title="Check a printed sticker"
        onClose={() => setChecking(false)}
        onRead={(code) => {
          setCheck(checkSticker(code, printed));
          setChecking(false);
        }}
      />
    </FormModal>
  );
}

type RowProps = { variant: Variant; copies: number; disabled: boolean; onChange: (n: number) => void };

/** One size: its name and barcode, and how many of its stickers to print (0 leaves it out). */
const CopiesRow = memo(function CopiesRow({ variant, copies, disabled, onChange }: RowProps) {
  const name = variantName(variant);
  return (
    <li className="flex flex-wrap items-center justify-between gap-3 px-3 py-2">
      <span className="grid min-w-0">
        <span className="truncate text-sm text-foreground">{name}</span>
        <span className="font-mono text-xs tabular-nums text-muted-foreground">
          {variant.barcode?.code}
          {variant.labels_printed > 0 ? ` · ${variant.labels_printed} printed before` : ""}
        </span>
      </span>
      <span className="flex items-center gap-1">
        <Button type="button" variant="outline" size="icon" className="size-11 sm:size-9" aria-label={`One less for ${name}`} disabled={disabled || copies === 0} onClick={() => onChange(copies - 1)}>
          <Minus aria-hidden strokeWidth={1.5} />
        </Button>
        <Input
          type="number"
          inputMode="numeric"
          min={0}
          max={MAX_COPIES}
          aria-label={`Labels for ${name}`}
          value={copies}
          disabled={disabled}
          className="h-11 w-16 text-center tabular-nums sm:h-9"
          onChange={(e) => onChange(Number(e.target.value))}
        />
        <Button type="button" variant="outline" size="icon" className="size-11 sm:size-9" aria-label={`One more for ${name}`} disabled={disabled || copies >= MAX_COPIES} onClick={() => onChange(copies + 1)}>
          <Plus aria-hidden strokeWidth={1.5} />
        </Button>
      </span>
    </li>
  );
});

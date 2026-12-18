"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { ArrowRight, Equal, Minus, PackagePlus, Plus, SlidersHorizontal } from "lucide-react";
import { useId } from "react";
import { Controller, useForm, useWatch } from "react-hook-form";

import { ChoiceToggle, type ChoiceOption } from "@/components/shared/choice-toggle";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { RollingNumber } from "@/components/shared/rolling-number";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import type { Variant } from "../api/schemas";
import { useAdjustStock } from "../api/variant-hooks";
import { useRequestKey } from "../lib/request-key";
import { MODE_LABEL, OPENING_NOTE, REASON_LABEL, adjustFormSchema, noteRequired, reasonFor, resultingStock, type AdjustFormValues, type StockMode, type StockReason } from "../lib/stock-adjust";
import { FieldGroup } from "./field-group";
import { variantName } from "./variant-row";

const MODES: ChoiceOption<StockMode>[] = [
  { value: "add", label: MODE_LABEL.add, icon: Plus },
  { value: "remove", label: MODE_LABEL.remove, icon: Minus },
  { value: "set", label: MODE_LABEL.set, icon: Equal },
];
const REASONS: ChoiceOption<StockReason>[] = [
  { value: "restock", label: REASON_LABEL.restock, icon: PackagePlus },
  { value: "adjustment", label: REASON_LABEL.adjustment, icon: SlidersHorizontal },
];
/** Quick amounts, added to whatever is typed. */
const STEPS = [5, 10, 25];
const MAX = 100000;
/** Which input an error code belongs to. */
const CODE_FIELD: Record<string, keyof AdjustFormValues> = { NO_CHANGE: "quantity", STOCK_BELOW_ZERO: "quantity", BELOW_RESERVED: "quantity" };
const LABEL = "tracking-label text-[0.65rem] uppercase text-muted-foreground";

type Props = { productId: string; variant: Variant; onClose: () => void; onDone: (message: string) => void };

/**
 * Changes one size's stock in place, under its row: what is on hand now stays in view beside what it will be, and
 * the second number moves as the quantity is typed. Add, remove or set an exact number, with a reason and a note.
 * The two sides sit side by side only when the form itself is wide, so it also fits the narrow stock popup.
 */
export function StockAdjuster({ productId, variant, onClose, onDone }: Props) {
  const qtyId = useId();
  const noteId = useId();
  // A retry of the same request sends the same key, so the stock is never changed twice. A changed request gets a new key.
  const keyFor = useRequestKey();
  const adjust = useAdjustStock(productId);
  const opening = variant.stock_on_hand === 0;
  const {
    control,
    register,
    handleSubmit,
    setError,
    setValue,
    formState: { errors },
  } = useForm<AdjustFormValues>({ resolver: zodResolver(adjustFormSchema), defaultValues: { mode: "add", quantity: "", reason: "restock", note: opening ? OPENING_NOTE : "" } });
  const v = useWatch({ control });
  const mode = (v.mode ?? "add") as StockMode;
  const reason = reasonFor(mode, v.reason ?? "restock");
  const typed = (v.quantity ?? "").trim();
  const qty = /^\d+$/.test(typed) ? Number(typed) : null;
  const result = resultingStock(mode, qty, variant.stock_on_hand);
  const needNote = noteRequired(mode, reason);
  const below = result !== null && result < 0;
  const delta = result === null ? 0 : result - variant.stock_on_hand;
  const step = (by: number) => setValue("quantity", String(Math.min(MAX, Math.max(0, (qty ?? 0) + by))), { shouldDirty: true, shouldValidate: !!errors.quantity });

  const submit = handleSubmit((values) => {
    const body = { mode: values.mode, quantity: Number(values.quantity), reason: reasonFor(values.mode, values.reason), ...(values.note ? { note: values.note } : {}) };
    adjust.mutate(
      { id: variant.id, key: keyFor(body), ...body },
      {
        onSuccess: (out) => {
          onDone(`Stock for ${variantName(variant)} is now ${out.stock_on_hand}.`);
          onClose();
        },
        onError: (e) => {
          const field = e instanceof ApiError ? CODE_FIELD[e.code] : undefined;
          if (field) setError(field, { message: errorMessage(e) });
          else if (e instanceof ApiError && e.code === "UNREACHABLE") setError("root", { message: "The server could not be reached. Nothing was changed. Press the button again to retry safely." });
          else setError("root", { message: errorMessage(e) });
        },
      },
    );
  });

  return (
    <form
      aria-label={`Adjust stock for ${variantName(variant)}`}
      noValidate
      className="@container border-t border-border bg-surface px-4 py-4 sm:px-5 sm:py-5"
      onSubmit={(e) => {
        e.preventDefault();
        e.stopPropagation();
        void submit();
      }}
      onKeyDown={(e) => {
        if (e.key !== "Escape" || adjust.isPending) return;
        // Esc closes only this, not whatever else is listening above it.
        e.stopPropagation();
        onClose();
      }}
    >
      <FieldGroup disabled={adjust.isPending} className="gap-5 @xl:grid-cols-[auto_minmax(0,1fr)] @xl:gap-8">
        <div className="flex flex-col gap-2">
          <div aria-hidden className="flex items-end gap-4">
            <div className="flex flex-col gap-1">
              <span className={LABEL}>On hand now</span>
              <span className="font-display text-4xl leading-none text-foreground tabular-nums">{variant.stock_on_hand.toLocaleString("en-IN")}</span>
            </div>
            <ArrowRight className="mb-1 size-5 shrink-0 text-muted-foreground" strokeWidth={1.5} />
            <div className="flex flex-col gap-1">
              <span className={LABEL}>After</span>
              <span className="flex items-end gap-2">
                <RollingNumber value={result ?? variant.stock_on_hand} className={cn("font-display text-4xl leading-none", below ? "text-danger" : result === null ? "text-muted-foreground" : "text-foreground")} />
                {delta !== 0 ? <span className={cn("mb-0.5 border px-1.5 py-0.5 text-xs tabular-nums", below ? "border-danger text-danger" : "border-border text-foreground")}>{delta > 0 ? "+" : "−"}
                    {Math.abs(delta).toLocaleString("en-IN")}</span> : null}
              </span>
            </div>
          </div>
          <p className="text-xs text-muted-foreground tabular-nums">In customers&apos; carts: {variant.reserved}</p>
          <p aria-live="polite" className={below ? "max-w-56 text-sm text-danger tabular-nums" : "sr-only"}>
            {result === null ? "" : below ? `That would leave ${result}. You cannot remove more than is in stock.` : `Stock will be ${result} (was ${variant.stock_on_hand})`}
          </p>
        </div>

        <div className="grid min-w-0 gap-4">
          <Controller control={control} name="mode" render={({ field }) => <ChoiceToggle label="What to do" options={MODES} value={field.value} onChange={field.onChange} disabled={adjust.isPending} className="grid-cols-3" itemClassName="justify-center px-3" />} />
          <FormField id={qtyId} label={mode === "set" ? "New stock number" : "Quantity"} error={errors.quantity?.message}>
            <div className="flex flex-wrap items-center gap-2">
              <div className="flex items-center gap-1">
                <Button type="button" variant="outline" size="icon" aria-label="One less" className="size-11 sm:size-9" disabled={(qty ?? 0) <= 0} onClick={() => step(-1)}>
                  <Minus aria-hidden strokeWidth={1.5} />
                </Button>
                <Input {...fieldProps(qtyId, errors.quantity?.message)} {...register("quantity")} inputMode="numeric" autoComplete="off" autoFocus className="h-11 w-24 text-center text-base tabular-nums sm:h-9 sm:text-sm" />
                <Button type="button" variant="outline" size="icon" aria-label="One more" className="size-11 sm:size-9" onClick={() => step(1)}>
                  <Plus aria-hidden strokeWidth={1.5} />
                </Button>
              </div>
              {mode === "set" ? null : (
                <div role="group" aria-label="Quick amounts" className="flex gap-1">
                  {STEPS.map((n) => (
                    <button key={n} type="button" onClick={() => step(n)} className="h-11 border border-border px-2.5 text-xs text-muted-foreground tabular-nums transition-[color,border-color,transform] duration-150 ease-out outline-none hover:border-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring active:scale-[0.97] disabled:opacity-50 sm:h-9">
                      +{n}
                    </button>
                  ))}
                </div>
              )}
            </div>
          </FormField>
          {mode === "add" ? <Controller control={control} name="reason" render={({ field }) => <ChoiceToggle label="Reason" options={REASONS} value={reason} onChange={field.onChange} disabled={adjust.isPending} itemClassName="px-3" />} /> : null}
          <FormField id={noteId} label={needNote ? "Note" : "Note (optional)"} error={errors.note?.message} hint={needNote ? "Say why, so the history makes sense." : undefined}>
            <Input {...fieldProps(noteId, errors.note?.message, needNote)} {...register("note")} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
          </FormField>
          {errors.root?.message ? (
            <p role="alert" className="text-sm text-danger">
              {errors.root.message}
            </p>
          ) : null}
          <div className="flex flex-wrap gap-2">
            <Button type="submit" className="h-11 px-4 sm:h-9">
              {adjust.isPending ? "Saving" : "Save stock"}
            </Button>
            <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={onClose}>
              Cancel
            </Button>
          </div>
        </div>
      </FieldGroup>
    </form>
  );
}

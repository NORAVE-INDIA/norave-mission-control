"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useId } from "react";
import { Controller, useForm, useWatch } from "react-hook-form";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { OptionSelect } from "@/components/shared/option-select";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";

import type { Variant } from "../api/schemas";
import { useAdjustStock } from "../api/variant-hooks";
import { useRequestKey } from "../lib/request-key";
import { MODE_LABEL, OPENING_NOTE, REASON_LABEL, adjustFormSchema, noteRequired, reasonFor, resultingStock, type AdjustFormValues, type StockMode } from "../lib/stock-adjust";
import { FieldGroup } from "./field-group";
import { variantName } from "./variant-row";

const MODE_ITEMS = (Object.keys(MODE_LABEL) as StockMode[]).map((m) => ({ value: m, label: MODE_LABEL[m] }));
const REASON_ITEMS = [
  { value: "restock", label: REASON_LABEL.restock },
  { value: "adjustment", label: REASON_LABEL.adjustment },
];
/** Which input an error code belongs to. */
const CODE_FIELD: Record<string, keyof AdjustFormValues> = { NO_CHANGE: "quantity", STOCK_BELOW_ZERO: "quantity", BELOW_RESERVED: "quantity" };

type Props = { productId: string; variant: Variant | null; onClose: () => void; onDone: (message: string) => void };

export function AdjustStockDialog({ productId, variant, onClose, onDone }: Props) {
  return variant ? <Body key={variant.id} productId={productId} variant={variant} onClose={onClose} onDone={onDone} /> : null;
}

function Body({ productId, variant, onClose, onDone }: Omit<Props, "variant"> & { variant: Variant }) {
  const qtyId = useId();
  const noteId = useId();
  const modeId = useId();
  const reasonId = useId();
  // A retry of the same request sends the same key, so the stock is never changed twice. A changed request gets a new key.
  const keyFor = useRequestKey();
  const adjust = useAdjustStock(productId);
  const opening = variant.stock_on_hand === 0;
  const {
    control,
    register,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<AdjustFormValues>({ resolver: zodResolver(adjustFormSchema), defaultValues: { mode: "add", quantity: "", reason: "restock", note: opening ? OPENING_NOTE : "" } });
  const v = useWatch({ control });
  const mode = (v.mode ?? "add") as StockMode;
  const reason = reasonFor(mode, v.reason ?? "restock");
  const qty = /^\d+$/.test((v.quantity ?? "").trim()) ? Number((v.quantity ?? "").trim()) : null;
  const result = resultingStock(mode, qty, variant.stock_on_hand);
  const needNote = noteRequired(mode, reason);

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
    <FormModal open onOpenChange={(o) => !o && onClose()} title="Adjust stock" description={`${variantName(variant)} (${variant.sku}). On hand now: ${variant.stock_on_hand}. In customers' carts: ${variant.reserved}.`} submitLabel="Save stock" savingLabel="Saving" pending={adjust.isPending} error={errors.root?.message} onSubmit={() => void submit()}>
      <FieldGroup disabled={adjust.isPending}>
        <div className="grid grid-cols-2 gap-3">
          <FormField id={modeId} label="What to do">
            <Controller control={control} name="mode" render={({ field }) => <OptionSelect id={modeId} value={field.value} items={MODE_ITEMS} onChange={field.onChange} />} />
          </FormField>
          <FormField id={reasonId} label="Reason">
            <Controller control={control} name="reason" render={({ field }) => <OptionSelect id={reasonId} value={reason} items={mode === "add" ? REASON_ITEMS : REASON_ITEMS.slice(1)} onChange={field.onChange} />} />
          </FormField>
        </div>
        <FormField id={qtyId} label={mode === "set" ? "New stock number" : "Quantity"} error={errors.quantity?.message}>
          <Input {...fieldProps(qtyId, errors.quantity?.message)} {...register("quantity")} inputMode="numeric" autoComplete="off" autoFocus className="h-11 text-base tabular-nums sm:h-9 sm:text-sm" />
        </FormField>
        <p aria-live="polite" className="min-h-5 text-sm text-foreground tabular-nums">
          {result === null ? "" : result < 0 ? `That would leave ${result}. You cannot remove more than is in stock.` : `Stock will be ${result} (was ${variant.stock_on_hand})`}
        </p>
        <FormField id={noteId} label={needNote ? "Note" : "Note (optional)"} error={errors.note?.message} hint={needNote ? "Say why, so the history makes sense." : undefined}>
          <Input {...fieldProps(noteId, errors.note?.message, needNote)} {...register("note")} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
        </FormField>
      </FieldGroup>
    </FormModal>
  );
}

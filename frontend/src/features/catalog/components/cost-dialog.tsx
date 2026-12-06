"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useId, useMemo } from "react";
import { Controller, useForm } from "react-hook-form";
import { z } from "zod";

import { DateField, todayIst } from "@/components/shared/date-field";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { PriceInput } from "@/components/shared/price-input";
import { PxSelect } from "@/components/shared/px-select";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";

import { type Costs, currentCost, useSetCost } from "../api/costs";
import type { Variant } from "../api/schemas";
import { FieldGroup } from "./field-group";
import { VariantChooser } from "./variant-chooser";

const COST_MESSAGE = "Write what one piece costs to buy.";

const schema = z.object({
  variantIds: z.array(z.string()).min(1, "Pick at least one size."),
  cost: z
    .number()
    .int()
    .nullable()
    .refine((v) => v !== null && v >= 1, COST_MESSAGE)
    .refine((v) => v === null || v <= 100_000_000, "Up to ₹10,00,000 for one piece."),
  vendorId: z.string(),
  startsOn: z.string().min(1, "Pick the day this cost starts."),
  note: z.string().max(200, "Keep the note to 200 characters."),
});
type Values = z.infer<typeof schema>;

const FIELD: Record<string, keyof Values> = { variant_ids: "variantIds", cost_paise: "cost", vendor_id: "vendorId", starts_on: "startsOn", note: "note" };

type Props = { productId: string; variants: readonly Variant[]; costs: Costs; open: boolean; onClose: () => void; onDone: (message: string) => void };

/** Set cost: one cost for the sizes picked, the vendor and the first day it applies (today or earlier, IST). */
export function CostDialog(props: Props) {
  return props.open ? <Body {...props} /> : null;
}

function Body({ productId, variants, costs, onClose, onDone }: Props) {
  const costId = useId();
  const vendorId = useId();
  const dayId = useId();
  const noteId = useId();
  const set = useSetCost(productId);
  const today = todayIst();
  // Start on the vendor the sizes are bought from now, when there is one and it is still active; say so when it is switched off.
  const current = variants.map((v) => currentCost(costs.items, v.id)).filter((c) => c?.vendor_id);
  const known = current.find((c) => costs.vendors.some((p) => p.id === c?.vendor_id))?.vendor_id ?? "";
  const gone = known ? "" : (current[0]?.vendor_name ?? "");
  const vendorItems = useMemo(() => [{ value: "", label: "None" }, ...costs.vendors.map((v) => ({ value: v.id, label: v.name }))], [costs.vendors]);
  const {
    control,
    handleSubmit,
    register,
    setError,
    formState: { errors },
  } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { variantIds: variants.map((v) => v.id), cost: null, vendorId: known, startsOn: today, note: "" },
  });

  const submit = handleSubmit((v) => {
    set.mutate(
      { variant_ids: v.variantIds, cost_paise: v.cost ?? 0, vendor_id: v.vendorId, starts_on: v.startsOn, note: v.note.trim() },
      {
        onSuccess: () => {
          onDone(`Purchase cost set for ${v.variantIds.length} ${v.variantIds.length === 1 ? "size" : "sizes"}.`);
          onClose();
        },
        onError: (e) => {
          const fields = e instanceof ApiError ? Object.entries(e.fields ?? {}).filter(([k]) => FIELD[k]) : [];
          if (fields.length) for (const [k, msg] of fields) setError(FIELD[k], { message: msg });
          else setError("root", { message: errorMessage(e) });
        },
      },
    );
  });

  return (
    <FormModal
      open
      onOpenChange={(o) => !o && onClose()}
      title="Set purchase cost"
      description="What one piece costs to buy, before delivery and packing. The cost before it ends on the day this one starts."
      submitLabel="Set cost"
      savingLabel="Saving"
      pending={set.isPending}
      error={errors.root?.message ?? (variants.length === 1 ? errors.variantIds?.message : undefined)}
      onSubmit={() => void submit()}
    >
      <FieldGroup disabled={set.isPending}>
        {variants.length > 1 ? <Controller control={control} name="variantIds" render={({ field }) => <VariantChooser variants={variants} selected={field.value} onChange={field.onChange} error={errors.variantIds?.message} />} /> : null}
        <FormField id={costId} label="Cost of one piece" error={errors.cost?.message}>
          <Controller control={control} name="cost" render={({ field }) => <PriceInput {...fieldProps(costId, errors.cost?.message)} value={field.value} onChange={field.onChange} onBlur={field.onBlur} />} />
        </FormField>
        <FormField id={vendorId} label="Bought from" error={errors.vendorId?.message} hint={gone ? `${gone} is switched off, so pick another or leave None.` : costs.vendors.length ? undefined : "Add vendors in Money, Vendors to pick one here."}>
          <Controller control={control} name="vendorId" render={({ field }) => <PxSelect id={vendorId} value={field.value} onChange={field.onChange} items={vendorItems} invalid={!!errors.vendorId} describedBy={errors.vendorId ? `${vendorId}-error` : undefined} className="h-11 w-full sm:h-9" />} />
        </FormField>
        <FormField id={dayId} label="From" error={errors.startsOn?.message} hint="Today or an earlier day.">
          <Controller control={control} name="startsOn" render={({ field }) => <DateField id={dayId} label="From" value={field.value} onChange={field.onChange} max={today} invalid={!!errors.startsOn} describedBy={errors.startsOn ? `${dayId}-error` : undefined} />} />
        </FormField>
        <FormField id={noteId} label="Note (optional)" error={errors.note?.message} hint="Why, for the history. Up to 200 characters.">
          <Input {...fieldProps(noteId, errors.note?.message, true)} {...register("note")} maxLength={200} autoComplete="off" className="h-11 text-base sm:h-9 sm:text-sm" />
        </FormField>
      </FieldGroup>
    </FormModal>
  );
}

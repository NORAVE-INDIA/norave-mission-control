"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useId } from "react";
import { type FieldValues, type Path, type UseFormSetError, useForm } from "react-hook-form";
import { z } from "zod";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useBatchAction, useCreateBatch } from "../api/hooks";
import type { BatchDetail, BatchInput } from "../api/schemas";
import { istDay } from "../lib/batch";

const whole = (label: string) => z.string().trim().regex(/^\d+$/, `Write the ${label} as a whole number.`);
const DAY = /^\d{4}-\d{2}-\d{2}$/;

const planSchema = z
  .object({
    pieces: whole("pieces"),
    go_ahead: whole("go ahead number"),
    opens_on: z.string().regex(DAY, "Choose the day reservations open."),
    closes_on: z.string().regex(DAY, "Choose the last day of reservations."),
    dispatch_by: z.string().regex(DAY, "Choose the day the pieces are dispatched by."),
    notes: z.string().max(1000, "Keep the notes to 1,000 characters."),
  })
  .refine((v) => Number(v.go_ahead) <= Number(v.pieces), { path: ["go_ahead"], message: "Use a number up to the pieces in the batch." })
  .refine((v) => v.closes_on >= v.opens_on, { path: ["closes_on"], message: "Reservations close on or after the day they open." })
  .refine((v) => v.dispatch_by > v.closes_on, { path: ["dispatch_by"], message: "The dispatch date comes after reservations close." });
type PlanValues = z.infer<typeof planSchema>;

/** Puts the server's field errors on their fields, and anything else above the buttons. */
export function showApiError<T extends FieldValues>(e: unknown, setError: UseFormSetError<T>, fields: readonly Path<T>[]) {
  let placed = false;
  if (e instanceof ApiError && e.fields) {
    for (const f of fields) {
      const msg = e.fields[f as string];
      if (msg) {
        setError(f, { message: msg });
        placed = true;
      }
    }
  }
  if (!placed) setError("root" as Path<T>, { message: errorMessage(e) });
}

const FIELDS = ["pieces", "go_ahead", "opens_on", "closes_on", "dispatch_by", "notes"] as const;

type Props = {
  /** Plan a new batch of this product, or edit `batch` when given. */
  productId: string;
  productName: string;
  batch?: BatchDetail;
  onClose: () => void;
  onSaved: (b: BatchDetail) => void;
};

/** Plan a product's next batch, or change a planned one. Nothing shows on the store until it opens. */
export function BatchPlanDialog({ productId, productName, batch, onClose, onSaved }: Props) {
  const ids = { pieces: useId(), go: useId(), opens: useId(), closes: useId(), dispatch: useId(), notes: useId() };
  const create = useCreateBatch(productId);
  const edit = useBatchAction(batch?.id ?? "", batch?.version ?? 0);
  const saving = create.isPending || edit.isPending;
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<PlanValues>({
    resolver: zodResolver(planSchema),
    defaultValues: batch
      ? { pieces: String(batch.pieces), go_ahead: String(batch.go_ahead), opens_on: batch.opens_on, closes_on: batch.closes_on, dispatch_by: batch.dispatch_by, notes: batch.notes }
      : { pieces: "", go_ahead: "", opens_on: istDay(0), closes_on: istDay(14), dispatch_by: istDay(60), notes: "" },
  });

  const submit = handleSubmit((v) => {
    const body: BatchInput = { ...v, pieces: Number(v.pieces), go_ahead: Number(v.go_ahead) };
    const done = { onSuccess: onSaved, onError: (e: unknown) => showApiError(e, setError, FIELDS) };
    if (batch) edit.mutate({ action: "edit", body }, done);
    else create.mutate(body, done);
  });

  const box = "h-11 text-base sm:h-9 sm:text-sm";
  return (
    <FormModal
      open
      onOpenChange={(o) => !o && onClose()}
      title={batch ? `Edit ${batch.label}` : "Plan a batch"}
      description={`${productName}. Shoppers see the batch only once you open it.`}
      submitLabel={batch ? "Save batch" : "Plan batch"}
      savingLabel="Saving"
      pending={saving}
      error={errors.root?.message}
      onSubmit={() => void submit()}
    >
      <fieldset disabled={saving} className="grid gap-4">
        <div className="grid grid-cols-2 gap-3">
          <FormField id={ids.pieces} label="Pieces in the batch" error={errors.pieces?.message}>
            <Input {...fieldProps(ids.pieces, errors.pieces?.message)} {...register("pieces")} inputMode="numeric" autoComplete="off" autoFocus className={box} />
          </FormField>
          <FormField id={ids.go} label="Made once this many are reserved" error={errors.go_ahead?.message}>
            <Input {...fieldProps(ids.go, errors.go_ahead?.message)} {...register("go_ahead")} inputMode="numeric" autoComplete="off" className={box} />
          </FormField>
        </div>
        <div className="grid gap-3 sm:grid-cols-3">
          <FormField id={ids.opens} label="Reservations open" error={errors.opens_on?.message}>
            <Input {...fieldProps(ids.opens, errors.opens_on?.message)} {...register("opens_on")} type="date" className={box} />
          </FormField>
          <FormField id={ids.closes} label="Last day of reservations" error={errors.closes_on?.message}>
            <Input {...fieldProps(ids.closes, errors.closes_on?.message)} {...register("closes_on")} type="date" min={istDay(0)} className={box} />
          </FormField>
          <FormField id={ids.dispatch} label="Dispatched by" error={errors.dispatch_by?.message}>
            <Input {...fieldProps(ids.dispatch, errors.dispatch_by?.message)} {...register("dispatch_by")} type="date" min={istDay(1)} className={box} />
          </FormField>
        </div>
        <FormField id={ids.notes} label="Notes (only the team sees these)" error={errors.notes?.message}>
          <Textarea {...fieldProps(ids.notes, errors.notes?.message)} {...register("notes")} rows={3} className="text-base sm:text-sm" />
        </FormField>
      </fieldset>
    </FormModal>
  );
}

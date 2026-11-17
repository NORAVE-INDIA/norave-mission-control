"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useId, useState } from "react";
import { Controller, useForm, useWatch } from "react-hook-form";
import { z } from "zod";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { PriceInput } from "@/components/shared/price-input";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage } from "@/lib/api/client";

import { useBatchAction } from "../api/hooks";
import type { BatchAction, BatchDetail } from "../api/schemas";
import { dayLabel, sizeLabel } from "../lib/batch";
import { showApiError } from "./batch-plan-dialog";

type Props = { batch: BatchDetail; action: BatchAction; onClose: () => void; onDone: (message: string) => void };

/** The dialog of one batch action. Edit is the plan dialog, opened by the page. */
export function BatchActionDialog(props: Props) {
  switch (props.action) {
    case "open":
    case "close":
    case "dispatch":
      return <Confirm {...props} />;
    case "go_ahead":
      return <GoAhead {...props} />;
    case "extend":
      return <Extend {...props} />;
    case "call_off":
      return <CallOff {...props} />;
    case "arrive":
      return <Arrive {...props} />;
    default:
      return null;
  }
}

function confirmWords(b: BatchDetail, action: BatchAction): { title: string; text: string; label: string; pending: string } {
  if (action === "open") {
    const list = b.list_untold > 0 ? ` ${b.list_untold} people on its Notify me list have not been told yet.` : "";
    return {
      title: `Open reservations for ${b.label}?`,
      text: `${b.product_name} turns Pre-order on the store straight away and shoppers can reserve its ${b.pieces} pieces until ${dayLabel(b.closes_on)}.${list}`,
      label: "Open reservations",
      pending: "Opening",
    };
  }
  if (action === "close") {
    return {
      title: `Close reservations for ${b.label}?`,
      text: "Shoppers can no longer reserve. Pieces already reserved stay with their orders.",
      label: "Close reservations",
      pending: "Closing",
    };
  }
  return { title: `Mark ${b.label} dispatched?`, text: "Every reserved piece has gone out. The dispatch clock stops.", label: "Mark dispatched", pending: "Saving" };
}

function Confirm({ batch, action, onClose, onDone }: Props) {
  const run = useBatchAction(batch.id, batch.version);
  const [error, setError] = useState<string | null>(null);
  const w = confirmWords(batch, action);
  return (
    <ConfirmDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={w.title}
      description={w.text}
      confirmLabel={w.label}
      pendingLabel={w.pending}
      pending={run.isPending}
      error={error}
      onConfirm={() =>
        run.mutate({ action: action as "open" | "close" | "dispatch" }, { onSuccess: () => onDone(`${batch.label}: ${w.label.toLowerCase()} done.`), onError: (e) => setError(errorMessage(e)) })
      }
    />
  );
}

const goAheadSchema = z.object({
  maker_name: z.string().trim().min(2, "Write the maker's name.").max(120, "Keep it to 120 characters."),
  cost_paise: z.number().int().nonnegative().nullable(),
});

function GoAhead({ batch, onClose, onDone }: Props) {
  const makerId = useId();
  const costId = useId();
  const run = useBatchAction(batch.id, batch.version);
  const {
    control,
    register,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<z.infer<typeof goAheadSchema>>({ resolver: zodResolver(goAheadSchema), defaultValues: { maker_name: batch.maker_name, cost_paise: batch.cost_paise } });
  const submit = handleSubmit((v) =>
    run.mutate({ action: "go_ahead", body: v }, { onSuccess: () => onDone(`${batch.label} is being made.`), onError: (e) => showApiError(e, setError, ["maker_name", "cost_paise"]) }),
  );
  return (
    <FormModal
      open
      onOpenChange={(o) => !o && onClose()}
      title={`Go ahead with ${batch.label}`}
      description={`${batch.held} of ${batch.pieces} are reserved. Reservations close now if they were still open.`}
      submitLabel="Go ahead"
      savingLabel="Saving"
      pending={run.isPending}
      error={errors.root?.message}
      onSubmit={() => void submit()}
    >
      <fieldset disabled={run.isPending} className="grid gap-4">
        <FormField id={makerId} label="Maker" error={errors.maker_name?.message}>
          <Input {...fieldProps(makerId, errors.maker_name?.message)} {...register("maker_name")} autoComplete="off" autoFocus className="h-11 text-base sm:h-9 sm:text-sm" />
        </FormField>
        <FormField id={costId} label="What the batch costs (optional)" error={errors.cost_paise?.message}>
          <Controller control={control} name="cost_paise" render={({ field }) => <PriceInput id={costId} value={field.value} onChange={field.onChange} />} />
        </FormField>
      </fieldset>
    </FormModal>
  );
}

function Extend({ batch, onClose, onDone }: Props) {
  const dayId = useId();
  const run = useBatchAction(batch.id, batch.version);
  const schema = z.object({ dispatch_by: z.string().refine((d) => d > batch.dispatch_by, "Choose a day after the one promised.") });
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<{ dispatch_by: string }>({ resolver: zodResolver(schema), defaultValues: { dispatch_by: "" } });
  const submit = handleSubmit((v) =>
    run.mutate({ action: "extend", body: v }, { onSuccess: () => onDone(`${batch.label} now dispatches by ${dayLabel(v.dispatch_by)}.`), onError: (e) => showApiError(e, setError, ["dispatch_by"]) }),
  );
  return (
    <FormModal
      open
      onOpenChange={(o) => !o && onClose()}
      title={`New dispatch date for ${batch.label}`}
      description={`Promised now: ${dayLabel(batch.dispatch_by)}. The date can move once, and only later. The store shows the new date.`}
      submitLabel="Save new date"
      savingLabel="Saving"
      pending={run.isPending}
      error={errors.root?.message}
      onSubmit={() => void submit()}
    >
      <FormField id={dayId} label="Dispatched by" error={errors.dispatch_by?.message}>
        <Input {...fieldProps(dayId, errors.dispatch_by?.message)} {...register("dispatch_by")} type="date" min={batch.dispatch_by} disabled={run.isPending} className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
    </FormModal>
  );
}

const callOffSchema = z.object({ reason: z.string().trim().min(3, "Say why, in a few words.").max(1000, "Keep it to 1,000 characters.") });

function CallOff({ batch, onClose, onDone }: Props) {
  const reasonId = useId();
  const run = useBatchAction(batch.id, batch.version);
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<{ reason: string }>({ resolver: zodResolver(callOffSchema), defaultValues: { reason: "" } });
  const submit = handleSubmit((v) =>
    run.mutate({ action: "call_off", body: v }, { onSuccess: () => onDone(`${batch.label} is called off.`), onError: (e) => showApiError(e, setError, ["reason"]) }),
  );
  const back = batch.state === "planned" ? "" : ` ${batch.product_name} goes back to Notify me on the store.`;
  return (
    <FormModal
      open
      onOpenChange={(o) => !o && onClose()}
      title={`Call off ${batch.label}?`}
      description={`The batch ends for good.${back}`}
      submitLabel="Call off"
      savingLabel="Calling off"
      destructive
      pending={run.isPending}
      error={errors.root?.message}
      onSubmit={() => void submit()}
    >
      <FormField id={reasonId} label="Why" error={errors.reason?.message}>
        <Textarea {...fieldProps(reasonId, errors.reason?.message)} {...register("reason")} rows={3} autoFocus disabled={run.isPending} className="text-base sm:text-sm" />
      </FormField>
    </FormModal>
  );
}

function Arrive({ batch, onClose, onDone }: Props) {
  const run = useBatchAction(batch.id, batch.version);
  const base = useId();
  const schema = z.object({ good: z.array(z.string().trim().regex(/^\d*$/, "Whole numbers only.")) });
  const {
    control,
    register,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<{ good: string[] }>({ resolver: zodResolver(schema), defaultValues: { good: batch.sizes.map((s) => String(s.held)) } });
  const good = useWatch({ control, name: "good" });
  const toStock = batch.sizes.reduce((n, s, i) => n + Math.max(0, Number(good?.[i] || 0) - s.held), 0);
  const submit = handleSubmit((v) => {
    const sizes = batch.sizes.map((s, i) => ({ variant_id: s.variant_id, good: Number(v.good[i] || 0) }));
    const short = batch.sizes.findIndex((s, i) => sizes[i].good < s.held);
    if (short >= 0) {
      setError(`good.${short}`, { message: `${batch.sizes[short].held} are reserved, so at least that many are needed.` });
      return;
    }
    run.mutate(
      { action: "arrive", body: { sizes } },
      {
        onSuccess: () => onDone(toStock > 0 ? `${batch.label} arrived. ${toStock} pieces went into stock.` : `${batch.label} arrived.`),
        onError: (e) => {
          const fields = (e as { fields?: Record<string, string> }).fields ?? {};
          let placed = false;
          batch.sizes.forEach((s, i) => {
            const msg = fields[`size:${s.variant_id}`];
            if (msg) {
              setError(`good.${i}`, { message: msg });
              placed = true;
            }
          });
          if (!placed) setError("root", { message: errorMessage(e) });
        },
      },
    );
  });
  return (
    <FormModal
      open
      onOpenChange={(o) => !o && onClose()}
      title={`${batch.label} arrived`}
      description="Count the good pieces of each size. Reserved pieces stay with their orders; the rest goes into stock."
      submitLabel="Save arrival"
      savingLabel="Saving"
      pending={run.isPending}
      error={errors.root?.message}
      onSubmit={() => void submit()}
    >
      <fieldset disabled={run.isPending} className="grid gap-3">
        {batch.sizes.map((s, i) => {
          const id = `${base}-${i}`;
          const msg = errors.good?.[i]?.message;
          return (
            <FormField key={s.variant_id} id={id} label={`${sizeLabel(s.size, s.colour)}, ${s.held} reserved`} error={msg}>
              <Input {...fieldProps(id, msg)} {...register(`good.${i}`)} inputMode="numeric" autoComplete="off" className="h-11 text-base tabular-nums sm:h-9 sm:text-sm" />
            </FormField>
          );
        })}
        <p aria-live="polite" className="text-sm text-foreground tabular-nums">
          {toStock > 0 ? `${toStock} pieces will go into stock.` : "Nothing goes into stock."}
        </p>
      </fieldset>
    </FormModal>
  );
}

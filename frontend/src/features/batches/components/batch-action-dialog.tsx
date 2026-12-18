"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { ScanBarcode } from "lucide-react";
import { useQueryClient } from "@tanstack/react-query";
import { useId, useRef, useState } from "react";
import { Controller, useForm, useWatch } from "react-hook-form";
import { z } from "zod";

import { DateField } from "@/components/shared/date-field";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { PriceInput } from "@/components/shared/price-input";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { ApiError, errorMessage } from "@/lib/api/client";

import { batchKeys, batchStep, readBatch, refundBatchOrders, useBatchAction } from "../api/hooks";
import type { BatchAction, BatchDetail } from "../api/schemas";
import { areReserved, countOf, dayLabel, scanArrival, sizeLabel } from "../lib/batch";
import { ArrivalScan } from "./arrival-scan";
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
  } = useForm<z.infer<typeof goAheadSchema>>({ resolver: zodResolver(goAheadSchema), defaultValues: { maker_name: batch.maker_name || (batch.purchase_order?.vendor_name ?? ""), cost_paise: batch.purchase_order ? null : batch.cost_paise } });
  // Footwear from a maker with no BIS licence in force asks first (12d): the question shows here, and Go ahead anyway
  // sends the same again with the person's yes.
  const [bisAsk, setBisAsk] = useState<string | null>(null);
  const submit = handleSubmit((v) =>
    run.mutate(
      { action: "go_ahead", body: { ...v, bis_ok: bisAsk !== null } },
      {
        onSuccess: () => onDone(`${batch.label} is being made.`),
        onError: (e) => (e instanceof ApiError && e.code === "BIS_ASK" ? setBisAsk(e.message) : showApiError(e, setError, ["maker_name", "cost_paise"])),
      },
    ),
  );
  return (
    <FormModal
      open
      onOpenChange={(o) => !o && onClose()}
      title={`Go ahead with ${batch.label}`}
      description={`${batch.held} of ${batch.pieces} are reserved. Reservations close now if they were still open.`}
      submitLabel={bisAsk ? "Go ahead anyway" : "Go ahead"}
      savingLabel="Saving"
      pending={run.isPending}
      error={errors.root?.message}
      onSubmit={() => void submit()}
    >
      <fieldset disabled={run.isPending} className="grid gap-4">
        <FormField id={makerId} label="Maker" error={errors.maker_name?.message}>
          <Input {...fieldProps(makerId, errors.maker_name?.message)} {...register("maker_name")} autoComplete="off" autoFocus className="h-11 text-base sm:h-9 sm:text-sm" />
        </FormField>
        {bisAsk ? (
          <p role="alert" className="border border-border bg-surface px-3 py-2 text-sm text-foreground">
            {bisAsk}
          </p>
        ) : null}
        {batch.purchase_order ? (
          <p className="text-sm text-muted-foreground">The batch costs what {batch.purchase_order.number} does.</p>
        ) : (
          <FormField id={costId} label="What the batch costs (optional)" error={errors.cost_paise?.message}>
            <Controller control={control} name="cost_paise" render={({ field }) => <PriceInput id={costId} value={field.value} onChange={field.onChange} />} />
          </FormField>
        )}
      </fieldset>
    </FormModal>
  );
}

function Extend({ batch, onClose, onDone }: Props) {
  const dayId = useId();
  const run = useBatchAction(batch.id, batch.version);
  const schema = z.object({ dispatch_by: z.string().refine((d) => d > batch.dispatch_by, "Choose a day after the one promised.") });
  const {
    control,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<{ dispatch_by: string }>({ resolver: zodResolver(schema), defaultValues: { dispatch_by: "" } });
  const submit = handleSubmit((v) =>
    run.mutate({ action: "extend", body: v }, { onSuccess: () => onDone(`${batch.label} now dispatches by ${dayLabel(v.dispatch_by)}. Its orders show the new date, and their shoppers are emailed.`), onError: (e) => showApiError(e, setError, ["dispatch_by"]) }),
  );
  return (
    <FormModal
      open
      onOpenChange={(o) => !o && onClose()}
      title={`New dispatch date for ${batch.label}`}
      description={`Promised now: ${dayLabel(batch.dispatch_by)}. The date can move once, and only later. The store shows the new date, every order holding its pieces takes it, and each shopper who paid is emailed the new date with the choice to cancel for a full refund.`}
      submitLabel="Save new date"
      savingLabel="Saving"
      pending={run.isPending}
      error={errors.root?.message}
      onSubmit={() => void submit()}
    >
      <FormField id={dayId} label="Dispatched by" error={errors.dispatch_by?.message}>
        <Controller control={control} name="dispatch_by" render={({ field }) => <DateField id={dayId} label="Dispatched by" value={field.value} onChange={field.onChange} min={batch.dispatch_by} invalid={!!errors.dispatch_by} disabled={run.isPending} />} />
      </FormField>
    </FormModal>
  );
}

const callOffSchema = z.object({ reason: z.string().trim().min(3, "Say why, in a few words.").max(1000, "Keep it to 1,000 characters.") });

function CallOff({ batch, onClose, onDone }: Props) {
  const reasonId = useId();
  const qc = useQueryClient();
  const [refunding, setRefunding] = useState(false);
  const [progress, setProgress] = useState("");
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<{ reason: string }>({ resolver: zodResolver(callOffSchema), defaultValues: { reason: "" } });
  const held = batch.held > 0;
  // Every paid order holding a piece is refunded first, in rounds, then the batch is called off.
  const refundAll = async (reason: string) => {
    let done = 0;
    let before = Infinity;
    try {
      // A round that refunds nothing, or leaves as many as before, stops the loop; so does a cap far above any batch.
      for (let round = 0; round < 50; round++) {
        const r = await refundBatchOrders(batch.id, reason);
        done += r.refunded;
        setProgress(`${done} ${done === 1 ? "order" : "orders"} refunded, ${r.left} left.`);
        if (r.left === 0) return true;
        if (r.refunded === 0 || r.left >= before) {
          const why = r.failed.map((f) => `${f.number}: ${f.message}`).join(" ");
          setError("root", { message: why || `${r.left} orders still hold pieces and could not be refunded here.` });
          return false;
        }
        before = r.left;
      }
      setError("root", { message: "Some orders are still left. Try calling off again." });
      return false;
    } catch (e) {
      showApiError(e, setError, ["reason"]);
      return false;
    }
  };
  // Reservations close first so nobody new reserves, then the orders are refunded and the batch is called off with
  // its latest version. A payment that slipped in before the close gets one more round.
  const callOff = async (reason: string) => {
    setRefunding(true);
    try {
      let b = batch;
      if (b.held > 0 && b.state === "open") b = await batchStep(b.id, "close", b.version);
      for (let attempt = 0; ; attempt++) {
        if ((b.held > 0 || attempt > 0) && !(await refundAll(reason))) return;
        b = await readBatch(b.id);
        try {
          const out = await batchStep(b.id, "call_off", b.version, { reason });
          qc.setQueryData(batchKeys.detail(out.id), out);
          onDone(held || attempt > 0 ? `${batch.label} is called off and its orders are refunded.` : `${batch.label} is called off.`);
          return;
        } catch (e) {
          if (!(e instanceof ApiError && e.code === "PIECES_RESERVED") || attempt >= 2) throw e;
        }
      }
    } catch (e) {
      showApiError(e, setError, ["reason"]);
    } finally {
      setRefunding(false);
      for (const key of [batchKeys.all, ["catalog"], ["people"], ["orders"]]) void qc.invalidateQueries({ queryKey: key });
    }
  };
  const submit = handleSubmit((v) => callOff(v.reason));
  const back = batch.state === "planned" ? "" : ` ${batch.product_name} goes back to Notify me on the store.`;
  const refunds = held ? ` Its ${batch.held} reserved ${batch.held === 1 ? "piece belongs" : "pieces belong"} to paid orders, so reservations close first, then each order is cancelled and refunded in full and its shopper is emailed. This cannot be undone.` : "";
  const pending = refunding;
  return (
    <FormModal
      open
      onOpenChange={(o) => !o && onClose()}
      title={`Call off ${batch.label}?`}
      description={`The batch ends for good.${back}${refunds}`}
      submitLabel={held ? "Call off and refund" : "Call off"}
      savingLabel={progress ? "Refunding" : "Calling off"}
      destructive
      pending={pending}
      error={errors.root?.message}
      onSubmit={() => void submit()}
    >
      <FormField id={reasonId} label="Why" error={errors.reason?.message} hint={held ? "Shown on each order's timeline too." : undefined}>
        <Textarea {...fieldProps(reasonId, errors.reason?.message, held)} {...register("reason")} rows={3} autoFocus disabled={pending} className="text-base sm:text-sm" />
      </FormField>
      {progress ? (
        <p role="status" className="text-sm text-muted-foreground">
          {progress}
        </p>
      ) : null}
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
    getValues,
    setValue,
    formState: { errors },
  } = useForm<{ good: string[] }>({ resolver: zodResolver(schema), defaultValues: { good: batch.sizes.map((s) => String(s.held)) } });
  const good = useWatch({ control, name: "good" });
  // Count by scanning (S17): while the form holds its untouched reserved numbers the first scan starts every size
  // at 0; typed numbers are kept and scans add to them. Read and set at once, so quick reads never miss each other.
  const [scanning, setScanning] = useState(false);
  // Before the first scan or typed number every size counts from 0; read and set at once, so quick reads agree.
  const started = useRef(false);
  const [fresh, setFresh] = useState(true);
  const begin = () => {
    started.current = true;
    setFresh(false);
  };
  const countOne = (i: number, step: 1 | -1 = 1) => {
    const next = scanArrival(getValues("good"), i, !started.current, step);
    begin();
    next.forEach((n, j) => setValue(`good.${j}`, String(n), { shouldValidate: true }));
    return next[i];
  };
  const toStock = batch.sizes.reduce((n, s, i) => n + Math.max(0, Number(good?.[i] || 0) - s.held), 0);
  const submit = handleSubmit((v) => {
    const sizes = batch.sizes.map((s, i) => ({ variant_id: s.variant_id, good: Number(v.good[i] || 0) }));
    const short = batch.sizes.findIndex((s, i) => sizes[i].good < s.held);
    if (short >= 0) {
      setError(`good.${short}`, { message: `${areReserved(batch.sizes[short].held)}, so at least that many are needed.` });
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
              <Input {...fieldProps(id, msg)} {...register(`good.${i}`)} onInput={() => begin()} inputMode="numeric" autoComplete="off" className="h-11 text-base tabular-nums sm:h-9 sm:text-sm" />
            </FormField>
          );
        })}
        <p aria-live="polite" className="text-sm text-foreground tabular-nums">
          {toStock > 0 ? `${toStock} pieces will go into stock.` : "Nothing goes into stock."}
        </p>
        <Button type="button" variant="outline" className="h-11 w-fit px-3 sm:h-9" onClick={() => setScanning(true)}>
          <ScanBarcode aria-hidden strokeWidth={1.5} />
          Count by scanning
        </Button>
      </fieldset>
      <ArrivalScan
        sizes={batch.sizes}
        counts={batch.sizes.map((_, i) => (fresh ? 0 : countOf(good?.[i])))}
        fresh={fresh}
        open={scanning}
        onClose={() => setScanning(false)}
        onCount={(i) => countOne(i)}
        onTakeOff={(i) => countOne(i, -1)}
      />
    </FormModal>
  );
}

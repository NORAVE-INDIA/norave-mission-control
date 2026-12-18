"use client";

import { ArrowLeft, ArrowRight, Ban, PackageCheck, Scissors, Send, Truck } from "lucide-react";
import Link from "next/link";
import { useCallback, useRef, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { DateField, dayLabel, todayIst } from "@/components/shared/date-field";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { PxSelect } from "@/components/shared/px-select";
import { StepFrame } from "@/components/shared/question-steps";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatDateIst } from "@/lib/format";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { type PO, type POForm, type POInput, usePOAction, usePOForm, useSavePO } from "../api/purchase-orders";
import { type DraftLine, POLines, piecesOf, sizeName } from "./po-lines";
import { OtherSizes, type PODraft, type POStep, POQuestion, poAnswered, poQuestion, poSteps } from "./po-questions";
import { POReceive } from "./po-receive";
import { BISNote } from "./vendor-licences";

export const PO_STATE_WORDS: Record<PO["state"], string> = {
  draft: "Draft",
  ordered: "Ordered",
  received: "Received",
  closed_short: "Closed short",
  cancelled: "Cancelled",
};

export type Draft = PODraft;

function draftOf(po: PO | null): Draft {
  if (!po) return { vendor_id: "", batch_id: "", expected_on: "", note: "", lines: [] };
  return {
    vendor_id: po.vendor_id, batch_id: po.batch_id, expected_on: po.expected_on, note: po.note,
    lines: po.lines.map((l) => ({ variant_id: l.variant_id, quantity: String(l.quantity), price: l.price_paise })),
  };
}

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="grid gap-1">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="text-sm text-foreground">{children}</dd>
    </div>
  );
}

/** A PO that no longer changes (or one this person only reads): who, what, by when, and each size. */
function POSummary({ po }: { po: PO }) {
  const prices = po.value_paise !== null;
  // Once ordered, each size says how many came in (12b1).
  const counting = po.state !== "draft" && po.state !== "cancelled";
  return (
    <div className="grid gap-5 p-4 sm:p-5">
      <dl className="grid gap-4 sm:grid-cols-2">
        <Fact label="Vendor">{po.vendor_name}</Fact>
        {po.batch_label ? (
          <Fact label="Batch it fills">
            <Link href={`/batches/${po.batch_id}`} className="underline underline-offset-4">
              {po.batch_label}
            </Link>
            {po.state === "ordered" ? <span className="mt-1 block text-xs text-muted-foreground">Its pieces come in with the batch&apos;s Arrived.</span> : null}
          </Fact>
        ) : null}
        <Fact label="Ready by">
          <span className="inline-flex flex-wrap items-center gap-2">
            {po.expected_on ? dayLabel(po.expected_on) : "Not given yet"}
            {po.late ? <Badge variant="destructive">Late</Badge> : null}
          </span>
        </Fact>
        {po.ordered_at ? <Fact label="Ordered">{`${formatDateIst(new Date(po.ordered_at))} by ${po.ordered_by_name}`}</Fact> : null}
        {po.end_reason ? <Fact label={po.state === "cancelled" ? "Cancelled" : "Closed short"}>{`${po.end_reason} (${po.ended_by_name})`}</Fact> : null}
        {po.note ? <Fact label="Note">{po.note}</Fact> : null}
      </dl>
      <div className="grid gap-2">
        <p className="text-sm">Sizes</p>
        <ul aria-label="Sizes on the order" className="border-t border-border">
          {po.lines.map((l) => (
            <li key={l.variant_id} className="flex items-baseline justify-between gap-3 border-b border-border py-2">
              <span className="grid min-w-0">
                <span className="truncate text-sm text-foreground">{sizeName(l)}</span>
                <span className="font-mono text-xs text-muted-foreground">{l.sku}</span>
              </span>
              <span className="shrink-0 text-right text-sm tabular-nums">
                {counting ? `${l.received} of ${l.quantity} in` : `${l.quantity} ${l.quantity === 1 ? "piece" : "pieces"}`}
                {l.price_paise !== null ? (
                  <span className="block text-xs text-muted-foreground">
                    {formatPaise(l.price_paise)} a piece
                    {l.landed_paise !== null && l.landed_paise !== l.price_paise ? `, ${formatPaise(l.landed_paise)} landed` : ""}
                  </span>
                ) : null}
              </span>
            </li>
          ))}
        </ul>
        <p className="text-sm tabular-nums">
          {po.pieces} {po.pieces === 1 ? "piece" : "pieces"}
          {prices ? `, ${formatPaise(po.value_paise ?? 0)} before GST` : ""}
        </p>
        {!prices ? <p className="text-xs text-muted-foreground">Prices are shown to owners, admins and finance.</p> : null}
        {po.eway_incoming ? (
          <p className="flex items-start gap-2 border-l-2 border-foreground pl-3 text-sm text-foreground">
            <Truck aria-hidden className="mt-0.5 size-4 shrink-0" strokeWidth={1.5} />
            The maker has no GSTIN and the goods are over the e-way bill limit, so NORAVÉ makes the e-way bill before they travel.
          </p>
        ) : null}
      </div>
      {po.money ? <POMoney po={po} money={po.money} /> : null}
      <p className="text-xs text-muted-foreground">
        Made by {po.created_by_name}
        {po.updated_by_name && po.version > 1 ? `, last changed by ${po.updated_by_name}` : ""}.
      </p>
    </div>
  );
}

/** What was paid against an order (12b2): the goods against its value, freight and packing, and each expense. */
function POMoney({ po, money }: { po: PO; money: NonNullable<PO["money"]> }) {
  return (
    <section aria-labelledby="po-money" className="grid gap-2 border-t border-border pt-4">
      <h3 id="po-money" className="text-xs tracking-[0.2em] text-muted-foreground uppercase">
        Paid
      </h3>
      <p className="text-sm tabular-nums">
        {formatPaise(money.goods_paise)} paid for the goods with GST, against an order of {formatPaise(po.value_paise ?? 0)} before GST
        {money.extras_paise > 0 ? `, ${formatPaise(money.extras_paise)} freight and packing before GST` : ""}
      </p>
      {money.expenses.length === 0 ? (
        <p className="text-xs text-muted-foreground">
          {po.state === "cancelled" ? "No expense names this order." : "No expense names this order yet. Choose it on an expense under Purchase order it pays."}
        </p>
      ) : (
        <ul aria-label="Expenses that pay this order" className="grid">
          {money.expenses.map((e) => (
            <li key={e.id} className="border-b border-border last:border-b-0">
              <Link href={`/expenses?expense=${encodeURIComponent(e.id)}`} className="flex min-h-11 items-center justify-between gap-3 py-2 text-sm hover:underline">
                <span className="min-w-0 truncate">
                  {dayLabel(e.day)}, {e.vendor_name}, {e.part === "extra" ? "freight and packing" : "goods"}
                </span>
                <span className="shrink-0 tabular-nums">{formatPaise(e.total_paise)}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
      {money.extras_paise > 0 ? <p className="text-xs text-muted-foreground">Landed is the price a piece with freight and packing spread in by value, over the pieces in (the pieces ordered until any come in).</p> : null}
    </section>
  );
}

type FieldsProps = {
  draft: Draft;
  form: POForm;
  po: PO | null;
  fields: Record<string, string>;
  disabled: boolean;
  set: <K extends keyof Draft>(k: K, v: Draft[K]) => void;
  onChangeLine: (index: number, next: DraftLine) => void;
  onRemoveLine: (index: number) => void;
};

/** A draft's fields: the vendor, the batch it fills, the day it will be ready, the sizes and a note. */
function DraftFields({ draft, form, po, fields, disabled, set, onChangeLine, onRemoveLine }: FieldsProps) {
  const vendors = form.vendors.map((v) => ({ value: v.id, label: v.name }));
  if (po && !vendors.some((v) => v.value === po.vendor_id)) vendors.push({ value: po.vendor_id, label: po.vendor_name, description: "Switched off since" } as (typeof vendors)[number]);
  const batches = [{ value: "", label: "None, stock to sell" }, ...form.batches.map((b) => ({ value: b.id, label: b.label }))];
  if (po?.batch_id && !batches.some((b) => b.value === po.batch_id)) batches.push({ value: po.batch_id, label: po.batch_label });
  const product = form.batches.find((b) => b.id === draft.batch_id)?.product_id ?? "";
  return (
    <fieldset disabled={disabled} className="grid gap-5 p-4 sm:p-5">
      <div className="grid gap-4 sm:grid-cols-2">
        <FormField id="po-vendor" label="Vendor" error={fields.vendor_id}>
          <PxSelect id="po-vendor" value={draft.vendor_id} onChange={(v) => set("vendor_id", v)} items={vendors} placeholder="Choose the vendor" invalid={Boolean(fields.vendor_id)} className="h-11 sm:h-9" />
        </FormField>
        <FormField id="po-batch" label="Batch it fills" error={fields.batch_id} hint="A pre-order batch takes that product's sizes only.">
          <PxSelect id="po-batch" value={draft.batch_id} onChange={(v) => set("batch_id", v)} items={batches} invalid={Boolean(fields.batch_id)} className="h-11 sm:h-9" />
          <OtherSizes form={form} draft={draft} product={product} onTakeOff={(lines) => set("lines", lines)} />
        </FormField>
      </div>
      <FormField id="po-ready" label="Ready by" error={fields.expected_on} hint="The day the maker said it will be ready. Needed to order.">
        <DateField id="po-ready" label="Ready by" value={draft.expected_on} min={todayIst()} clearable placeholder="Not given yet" onChange={(v) => set("expected_on", v)} invalid={Boolean(fields.expected_on)} />
      </FormField>
      <div className="border-t border-border pt-4">
        <POLines lines={draft.lines} sizes={form.sizes} product={product} errors={fields} prices disabled={disabled} onLines={(l) => set("lines", l)} onChangeLine={onChangeLine} onRemoveLine={onRemoveLine} />
      </div>
      <FormField id="po-note" label="Note for the team" error={fields.note}>
        <Textarea {...fieldProps("po-note", fields.note)} value={draft.note} maxLength={500} rows={2} onChange={(e) => set("note", e.target.value)} />
      </FormField>
    </fieldset>
  );
}

function SheetSkeleton() {
  return (
    <div aria-busy aria-label="Loading the purchase order" className="grid gap-5 p-4 sm:p-5">
      {[0, 1, 2, 3, 4].map((i) => (
        <div key={i} className="grid gap-2">
          <Skeleton className="h-3 w-24" />
          <Skeleton className={cn("h-9", skeletonWidth(i))} />
        </div>
      ))}
    </div>
  );
}

type Props = {
  /** The PO to open, or null for a new one. */
  po: PO | null;
  /** What a new one starts with, such as Order more on the sizes running low (12c). */
  start?: Draft;
  onClose: () => void;
  /** After a save or an action, with what was said. */
  onDone: (po: PO, said: string) => void;
};

/**
 * One purchase order (12a). A draft changes freely for owners, admins and finance; Save and order sends it to the
 * maker, after which its sizes are fixed. Cancel asks for a reason. Everyone else reads it; operations see no prices.
 */
export function POSheet({ po, start, onClose, onDone }: Props) {
  const { can } = useSession();
  const editable = po ? po.state === "draft" && po.can_manage : can("purchases.manage");
  const form = usePOForm(po?.id ?? "", editable);
  const save = useSavePO();
  const act = usePOAction();
  const [draft, setDraft] = useState<Draft>(() => (po ? draftOf(po) : (start ?? draftOf(null))));
  // The version this sheet last read or saved: a refresh never lets a save go over someone else's change. The sheet stays
  // mounted across its own saves (keyed by the PO, not its version), so what is typed is never wiped by a refresh.
  const [version, setVersion] = useState(po?.version ?? 0);
  // A new PO once saved: a second tap saves over it, never makes another.
  const [savedId, setSavedId] = useState(po?.id ?? null);
  const body_ = useRef<HTMLDivElement>(null);
  // Cancel (nothing in yet) or close short (the rest is not coming), each asking for a reason; and Receive (12b1).
  const [ending, setEnding] = useState<"cancel" | "close-short" | null>(null);
  const [receiving, setReceiving] = useState(false);
  // Footwear from a maker with no BIS licence in force asks first (12d): the saved draft waits for the answer.
  const [bisAsk, setBisAsk] = useState<{ x: PO; message: string } | null>(null);
  const [reason, setReason] = useState("");
  const sending = useRef(false);
  // Said here before anything is sent: ordering needs the day it will be ready, so a new PO is never saved and left unordered.
  const [own, setOwn] = useState<Record<string, string>>({});
  // A new order asks one question at a time (E8c); Order more starts at its sizes, every question already reachable.
  const [step, setStep] = useState<POStep>(start ? "sizes" : "maker");
  const [reached, setReached] = useState(start ? 5 : 0);
  const [dir, setDir] = useState(1);
  const busy = save.isPending || act.isPending;
  const err = (save.error ?? act.error) instanceof ApiError ? ((save.error ?? act.error) as ApiError) : null;
  const fields = { ...own, ...(err?.fields ?? {}) };
  const { reset: resetSave } = save;
  const { reset: resetAct } = act;
  const clear = useCallback(() => {
    setOwn({});
    resetSave();
    resetAct();
  }, [resetSave, resetAct]);
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => {
    clear();
    setDraft((d) => ({ ...d, [k]: v }));
  };
  const changeLine = useCallback(
    (i: number, next: DraftLine) => {
      clear();
      setDraft((d) => ({ ...d, lines: d.lines.map((l, j) => (j === i ? next : l)) }));
    },
    [clear],
  );
  const removeLine = useCallback(
    (i: number) => {
      clear();
      setDraft((d) => ({ ...d, lines: d.lines.filter((_, j) => j !== i) }));
    },
    [clear],
  );

  const body = (): POInput => ({
    version,
    vendor_id: draft.vendor_id,
    batch_id: draft.batch_id,
    expected_on: draft.expected_on,
    note: draft.note,
    lines: draft.lines.map((l) => ({ variant_id: l.variant_id, quantity: piecesOf(l.quantity), price_paise: l.price ?? 0 })),
  });
  // After a refusal the first problem is brought into view, as the form is long on a phone.
  const showProblem = () =>
    window.setTimeout(() => body_.current?.querySelector('[aria-invalid="true"], [role="alert"]')?.scrollIntoView?.({ block: "center", behavior: "smooth" }), 50);
  const submit = async (andOrder: boolean) => {
    if (sending.current) return;
    // A line with no price is never saved at ₹0 by accident (it would also start the next order of that size at ₹0).
    const mine: Record<string, string> = {};
    draft.lines.forEach((l, i) => {
      if (l.price === null) mine[`lines.${i}`] = "Give the price a piece before GST, or 0.";
    });
    if (andOrder && !draft.expected_on) mine.expected_on = "Give the day the maker said it will be ready before ordering.";
    if (Object.keys(mine).length > 0) {
      setOwn(mine);
      showProblem();
      return;
    }
    sending.current = true;
    try {
      const x = await save.mutateAsync({ id: savedId, body: body() });
      setSavedId(x.id);
      setVersion(x.version);
      if (!andOrder) {
        onDone(x, `${x.number} is saved as a draft.`);
        return;
      }
      try {
        const y = await act.mutateAsync({ id: x.id, action: "order", version: x.version });
        onDone(y, `${y.number} is ordered from ${y.vendor_name}.`);
      } catch (e) {
        if (e instanceof ApiError && e.code === "BIS_ASK") {
          setBisAsk({ x, message: e.message });
          return;
        }
        // Saved but not sent: the draft opens with the reason, so nothing is saved twice.
        onDone(x, `${x.number} is saved as a draft but not ordered. ${errorMessage(e)}`);
      }
    } catch {
      showProblem(); // said on the fields or above them
    } finally {
      sending.current = false;
    }
  };

  const fresh = po === null;
  const steps = poSteps(form.data, draft);
  const at = Math.max(0, steps.indexOf(step));
  const go = (i: number) => {
    const to = Math.max(0, Math.min(i, steps.length - 1));
    setDir(to >= at ? 1 : -1);
    setStep(steps[to]);
    setReached((r) => Math.max(r, to));
  };
  const goTo = (s: POStep) => go(steps.indexOf(s));
  const answered = poAnswered(step, draft);
  const q = poQuestion(step, draft);

  const shown = new Set(["vendor_id", "batch_id", "expected_on", "note", "lines", ...draft.lines.map((_, i) => `lines.${i}`)]);
  const general = err && (!editable || !Object.keys(fields).some((f) => shown.has(f)));
  const mayCancel = po !== null && po.can_manage && (po.state === "draft" || po.state === "ordered") && po.received === 0;
  // A batch's order ends with the batch (Arrived, or calling it off), never closed short by hand.
  const mayClose = po !== null && po.can_manage && po.state === "ordered" && po.batch_id === "";
  const mayReceive = po !== null && po.can_receive && po.state === "ordered";
  const title = po ? po.number : "New purchase order";
  const description = po ? `${PO_STATE_WORDS[po.state]}, ${po.vendor_name}` : "An order to a maker, a few questions at a time.";

  return (
    <DetailSheet
      open
      onOpenChange={(o) => !o && !busy && onClose()}
      title={title}
      description={description}
      footer={
        fresh && editable ? (
          <div className="flex w-full flex-wrap items-center justify-between gap-2">
            {at > 0 ? (
              <Button type="button" variant="outline" className="h-11 gap-2 px-4 sm:h-9" disabled={busy} onClick={() => go(at - 1)}>
                <ArrowLeft aria-hidden strokeWidth={1.5} />
                Back
              </Button>
            ) : (
              <span />
            )}
            {step === "check" ? (
              <div className="ml-auto flex flex-wrap items-center justify-end gap-2">
                <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={busy || !form.data} onClick={() => void submit(false)}>
                  {save.isPending && !act.isPending ? "Saving" : "Save draft"}
                </Button>
                <Button type="button" className="h-11 gap-2 px-4 sm:h-9" disabled={busy || !form.data} onClick={() => void submit(true)}>
                  <Send aria-hidden strokeWidth={1.5} />
                  {act.isPending ? "Ordering" : "Save and order"}
                </Button>
              </div>
            ) : (
              <div className="flex items-center gap-3">
                {!answered && q.need ? <p className="text-xs text-muted-foreground">{q.need}</p> : null}
                <Button type="submit" form="po-question" className="h-11 gap-2 px-4 sm:h-9" disabled={busy || !form.data || !answered}>
                  Next
                  <ArrowRight aria-hidden strokeWidth={1.75} />
                </Button>
              </div>
            )}
          </div>
        ) : editable || mayCancel || mayClose || mayReceive ? (
          <div className="flex flex-wrap items-center gap-2">
            {editable ? (
              <>
                <Button type="button" className="h-11 gap-2 px-4 sm:h-9" disabled={busy || !form.data} onClick={() => void submit(true)}>
                  <Send aria-hidden strokeWidth={1.5} />
                  {act.isPending ? "Ordering" : "Save and order"}
                </Button>
                <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={busy || !form.data} onClick={() => void submit(false)}>
                  {save.isPending && !act.isPending ? "Saving" : "Save draft"}
                </Button>
              </>
            ) : null}
            {mayReceive ? (
              <Button type="button" className="h-11 gap-2 px-4 sm:h-9" disabled={busy} onClick={() => setReceiving(true)}>
                <PackageCheck aria-hidden strokeWidth={1.5} />
                Receive pieces
              </Button>
            ) : null}
            {mayClose && po.received > 0 ? (
              <Button type="button" variant="outline" className="h-11 gap-2 px-4 sm:h-9" disabled={busy} onClick={() => { act.reset(); setEnding("close-short"); }}>
                <Scissors aria-hidden strokeWidth={1.5} />
                Close short
              </Button>
            ) : null}
            {mayCancel ? (
              <Button type="button" variant="outline" className="h-11 gap-2 px-4 sm:h-9" disabled={busy} onClick={() => { act.reset(); setEnding("cancel"); }}>
                <Ban aria-hidden strokeWidth={1.5} />
                Cancel order
              </Button>
            ) : null}
          </div>
        ) : po && po.state === "draft" ? (
          <p className="text-sm text-muted-foreground">Owners, admins and finance change and order purchase orders.</p>
        ) : null
      }
    >
      <div ref={body_}>
      {po ? (
        <div className="px-4 pt-4 sm:px-5">
          <BISNote bis={po.bis} vendorName={po.vendor_name} />
        </div>
      ) : null}
      {general && !ending && !bisAsk ? (
        <p role="alert" className="px-4 pt-4 text-sm text-danger sm:px-5">
          {errorMessage(err)}
        </p>
      ) : null}
      {editable ? (
        form.data ? (
          fresh ? (
            <StepFrame formId="po-question" stepKey={step} at={at} count={steps.length} reached={Math.min(reached, steps.length - 1)} dir={dir} title={q.title} help={q.help}
              disabled={busy} onGo={go} onNext={() => step !== "check" && answered && go(at + 1)}>
              <POQuestion step={step} draft={draft} form={form.data} fields={fields} disabled={busy} set={set} onChangeLine={changeLine} onRemoveLine={removeLine} onGo={goTo} />
            </StepFrame>
          ) : (
            <DraftFields draft={draft} form={form.data} po={po} fields={fields} disabled={busy} set={set} onChangeLine={changeLine} onRemoveLine={removeLine} />
          )
        ) : form.error ? (
          <p role="alert" className="p-4 text-sm text-danger sm:p-5">
            {errorMessage(form.error)}
          </p>
        ) : (
          <SheetSkeleton />
        )
      ) : po ? (
        <POSummary po={po} />
      ) : null}
      </div>
      {po ? (
        <ConfirmDialog
          open={ending !== null}
          onOpenChange={(o) => {
            if (act.isPending || o) return;
            setEnding(null);
            act.reset();
            setReason("");
          }}
          title={ending === "close-short" ? `Close ${po.number} short?` : `Cancel ${po.number}?`}
          description={
            ending === "close-short"
              ? `The ${po.received} pieces in stay; the rest is no longer expected and it is no longer late.`
              : "It keeps its number and stays readable with the reason. Tell the maker as well."
          }
          confirmLabel={ending === "close-short" ? "Close it short" : "Yes, cancel it"}
          pendingLabel={ending === "close-short" ? "Closing" : "Cancelling"}
          pending={act.isPending}
          submitDisabled={reason.trim() === ""}
          destructive={ending === "cancel"}
          error={act.error ? errorMessage(act.error) : null}
          onConfirm={() =>
            ending &&
            act.mutate(
              { id: po.id, action: ending, version: po.version, reason: reason.trim() },
              { onSuccess: (x) => { setEnding(null); setReason(""); onDone(x, ending === "close-short" ? `${x.number} is closed short.` : `${x.number} is cancelled.`); } },
            )
          }
        >
          <FormField id="po-reason" label={ending === "close-short" ? "Why the rest is not coming" : "Why it is cancelled"} hint={ending === "close-short" ? "For example: the maker ran out of leather." : "For example: the maker could not make it in time."}>
            <Textarea {...fieldProps("po-reason", undefined, true)} value={reason} maxLength={300} rows={2} onChange={(e) => setReason(e.target.value)} />
          </FormField>
        </ConfirmDialog>
      ) : null}
      <ConfirmDialog
        open={bisAsk !== null}
        onOpenChange={(o) => {
          if (o || act.isPending || !bisAsk) return;
          const { x } = bisAsk;
          setBisAsk(null);
          act.reset();
          onDone(x, `${x.number} is saved as a draft and not ordered.`);
        }}
        title="Order without a BIS licence?"
        description={bisAsk?.message ?? ""}
        confirmLabel="Order anyway"
        pendingLabel="Ordering"
        pending={act.isPending}
        error={act.error && !(act.error instanceof ApiError && act.error.code === "BIS_ASK") ? errorMessage(act.error) : null}
        onConfirm={() =>
          bisAsk &&
          act.mutate(
            { id: bisAsk.x.id, action: "order", version: bisAsk.x.version, bisOk: true },
            { onSuccess: (y) => { setBisAsk(null); onDone(y, `${y.number} is ordered from ${y.vendor_name}, with no BIS licence on record.`); } },
          )
        }
      />
      {receiving && po ? <POReceive po={po} onClose={() => setReceiving(false)} onDone={(x, said) => { setReceiving(false); onDone(x, said); }} /> : null}
    </DetailSheet>
  );
}

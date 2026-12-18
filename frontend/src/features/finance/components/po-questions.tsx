"use client";

import { CalendarClock, CircleHelp, Factory, Layers, Store } from "lucide-react";

import { DateField, addDays, dayLabel, todayIst } from "@/components/shared/date-field";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { PxSelect } from "@/components/shared/px-select";
import { type Answer, Answers, type CheckRow, CheckRows } from "@/components/shared/question-steps";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { formatPaise } from "@/lib/money";

import type { POForm } from "../api/purchase-orders";
import { type DraftLine, POLines, piecesOf } from "./po-lines";

/** The draft a new purchase order builds, the same as the sheet's. */
export type PODraft = { vendor_id: string; batch_id: string; expected_on: string; note: string; lines: DraftLine[] };

/**
 * A new purchase order, one question at a time (E8c, owner: "it should be like a step-by-step thing, just we had in the
 * discounts"): who makes it, what it fills (only when a batch is open), the sizes, the day it is ready, a note, and a
 * last look with Save draft and Save and order.
 */
export type POStep = "maker" | "fills" | "sizes" | "ready" | "note" | "check";

export function poSteps(form: POForm | undefined, draft: PODraft): POStep[] {
  const fills = (form?.batches.length ?? 0) > 0 || draft.batch_id !== "";
  return fills ? ["maker", "fills", "sizes", "ready", "note", "check"] : ["maker", "sizes", "ready", "note", "check"];
}

/** A size is ready to go on when it has pieces and a price (0 is a price; empty is not, so nothing is saved at ₹0 by accident). */
const lineDone = (l: DraftLine) => piecesOf(l.quantity) > 0 && l.price !== null;

export function poAnswered(step: POStep, draft: PODraft): boolean {
  if (step === "maker") return draft.vendor_id !== "";
  if (step === "sizes") return draft.lines.length > 0 && draft.lines.every(lineDone);
  return true;
}

/** Each question's words: what is asked, how to answer, and what is still missing when Next waits. */
export function poQuestion(step: POStep, draft: PODraft): { title: string; help: string; need: string } {
  switch (step) {
    case "maker":
      return { title: "Who makes it?", help: "The vendor making these pieces. Makers you ordered from before come first.", need: "Choose who makes it." };
    case "fills":
      return { title: "What is it for?", help: "Stock to sell as it comes in, or a pre-order batch it fills.", need: "" };
    case "sizes":
      return {
        title: "Which sizes, and how many?",
        help: "Add each size with its pieces and the price a piece before GST. A size starts at its last price.",
        need: draft.lines.length === 0 ? "Add at least one size." : "Give each size its pieces and price.",
      };
    case "ready":
      return { title: "When will it be ready?", help: "The day the maker said. Ordering needs it; a draft can wait.", need: "" };
    case "note":
      return { title: "Anything for the team?", help: "A line the team sees on the order, like the leather agreed. Leave it empty if not.", need: "" };
    case "check":
      return { title: "Ready to send?", help: "Check each answer, and tap Change to fix one. Save and order sends it to the maker.", need: "" };
  }
}

const WEEKS = [2, 3, 4, 6] as const;

type Props = {
  step: POStep;
  draft: PODraft;
  form: POForm;
  fields: Record<string, string>;
  disabled: boolean;
  set: <K extends keyof PODraft>(k: K, v: PODraft[K]) => void;
  onChangeLine: (index: number, next: DraftLine) => void;
  onRemoveLine: (index: number) => void;
  onGo: (step: POStep) => void;
};

/** The body of one question. */
export function POQuestion({ step, draft, form, fields, disabled, set, onChangeLine, onRemoveLine, onGo }: Props) {
  const q = poQuestion(step, draft);
  const vendor = form.vendors.find((v) => v.id === draft.vendor_id);
  const product = form.batches.find((b) => b.id === draft.batch_id)?.product_id ?? "";
  switch (step) {
    case "maker":
      return <MakerQuestion label={q.title} form={form} value={draft.vendor_id} error={fields.vendor_id} onPick={(v) => set("vendor_id", v)} />;
    case "fills": {
      const answers: Answer<string>[] = [
        { value: "", label: "Stock to sell", hint: "Pieces for the shelf, sold as they come in.", icon: Store },
        ...form.batches.map((b) => ({ value: b.id, label: b.label, hint: "A pre-order batch: only its product's sizes go on the order.", icon: Layers })),
      ];
      return (
        <div className="grid gap-2">
          <Answers label={q.title} answers={answers} picked={[draft.batch_id]} onPick={(v) => set("batch_id", v)} />
          <OtherSizes form={form} draft={draft} product={product} onTakeOff={(lines) => set("lines", lines)} />
          {fields.batch_id ? <p role="alert" className="text-xs text-danger">{fields.batch_id}</p> : null}
        </div>
      );
    }
    case "sizes":
      return (
        <div className="grid gap-2">
          <POLines lines={draft.lines} sizes={form.sizes} product={product} errors={fields} prices disabled={disabled} onLines={(l) => set("lines", l)}
            onChangeLine={onChangeLine} onRemoveLine={onRemoveLine} maker={vendor ? { id: vendor.id, name: vendor.name } : undefined} />
          <OtherSizes form={form} draft={draft} product={product} onTakeOff={(lines) => set("lines", lines)} />
        </div>
      );
    case "ready": {
      const today = todayIst();
      const picks: Answer<string>[] = [
        ...WEEKS.map((w) => ({ value: addDays(today, w * 7), label: `In ${w} weeks`, hint: dayLabel(addDays(today, w * 7)), icon: CalendarClock })),
        { value: "", label: "Not known yet", hint: "Saved as a draft. Ordering needs the day.", icon: CircleHelp },
      ];
      return (
        <div className="grid gap-3">
          <Answers label={q.title} answers={picks} picked={[draft.expected_on]} onPick={(v) => set("expected_on", v)} />
          <FormField id="po-ready" label="Or pick the day" error={fields.expected_on}>
            <DateField id="po-ready" label="Ready by" value={draft.expected_on} min={today} clearable placeholder="Not given yet" onChange={(v) => set("expected_on", v)}
              invalid={Boolean(fields.expected_on)} />
          </FormField>
        </div>
      );
    }
    case "note":
      return (
        <FormField id="po-note" label="Note for the team" error={fields.note}>
          <Textarea {...fieldProps("po-note", fields.note)} value={draft.note} maxLength={500} rows={3} onChange={(e) => set("note", e.target.value)} />
        </FormField>
      );
    case "check":
      return <POCheck draft={draft} form={form} fields={fields} onGo={onGo} />;
  }
}

/** Up to this many vendors are answers to tap; past it they are a list to choose from, with the known makers still on top. */
const TAP = 6;

function MakerQuestion({ label, form, value, error, onPick }: { label: string; form: POForm; value: string; error?: string; onPick: (id: string) => void }) {
  const made = new Map<string, number>();
  for (const z of form.sizes) if (z.cost_vendor_id) made.set(z.cost_vendor_id, (made.get(z.cost_vendor_id) ?? 0) + 1);
  const hint = (id: string) => {
    const n = made.get(id) ?? 0;
    return n === 0 ? undefined : n === 1 ? "Made 1 of your sizes before" : `Made ${n} of your sizes before`;
  };
  const sorted = [...form.vendors].sort((a, b) => (made.get(b.id) ?? 0) - (made.get(a.id) ?? 0));
  const many = sorted.length > TAP;
  const tap = (many ? sorted.filter((v) => made.has(v.id)).slice(0, 4) : sorted).map((v) => ({ value: v.id, label: v.name, hint: hint(v.id), icon: Factory }));
  if (form.vendors.length === 0) return <p className="text-sm text-muted-foreground">No vendor yet. Add the maker under Vendors first.</p>;
  return (
    <div className="grid gap-3">
      {tap.length > 0 ? <Answers label={label} answers={tap} picked={[value]} onPick={onPick} /> : null}
      {many ? (
        <FormField id="po-vendor" label={tap.length > 0 ? "Or another vendor" : "Vendor"}>
          <PxSelect id="po-vendor" value={tap.some((t) => t.value === value) ? "" : value} onChange={onPick} items={sorted.map((v) => ({ value: v.id, label: v.name }))}
            placeholder="Choose the vendor" className="h-11 sm:h-9" />
        </FormField>
      ) : null}
      {error ? <p role="alert" className="text-xs text-danger">{error}</p> : null}
    </div>
  );
}

/** Sizes of another product than the batch's, said at once with a way to take them off, rather than refused on saving. */
export function OtherSizes({ form, draft, product, onTakeOff }: { form: POForm; draft: PODraft; product: string; onTakeOff: (lines: DraftLine[]) => void }) {
  if (!product) return null;
  const productOf = new Map(form.sizes.map((z) => [z.variant_id, z.product_id]));
  const others = draft.lines.filter((l) => productOf.get(l.variant_id) !== product).length;
  if (others === 0) return null;
  return (
    <p className="flex flex-wrap items-center gap-x-2 text-xs text-danger">
      {others === 1 ? "1 size on the order is" : `${others} sizes on the order are`} not this batch&apos;s product.
      <Button type="button" variant="link" className="h-11 px-0 text-xs sm:h-9" onClick={() => onTakeOff(draft.lines.filter((l) => productOf.get(l.variant_id) === product))}>
        Take them off
      </Button>
    </p>
  );
}

function POCheck({ draft, form, fields, onGo }: { draft: PODraft; form: POForm; fields: Record<string, string>; onGo: (step: POStep) => void }) {
  const pieces = draft.lines.reduce((n, l) => n + piecesOf(l.quantity), 0);
  const value = draft.lines.reduce((n, l) => n + piecesOf(l.quantity) * (l.price ?? 0), 0);
  const lineError = draft.lines.map((_, i) => fields[`lines.${i}`]).find(Boolean);
  const batch = form.batches.find((b) => b.id === draft.batch_id);
  const fills = poSteps(form, draft).includes("fills");
  const rows: CheckRow[] = [
    { label: "Maker", value: form.vendors.find((v) => v.id === draft.vendor_id)?.name ?? "Not chosen", error: fields.vendor_id, onChange: () => onGo("maker") },
    ...(fills ? [{ label: "For", value: batch?.label ?? "Stock to sell", error: fields.batch_id, onChange: () => onGo("fills") }] : []),
    {
      label: "Sizes",
      value: `${draft.lines.length} ${draft.lines.length === 1 ? "size" : "sizes"}, ${pieces} ${pieces === 1 ? "piece" : "pieces"}, ${formatPaise(value)} before GST`,
      error: fields.lines ?? lineError,
      onChange: () => onGo("sizes"),
    },
    { label: "Ready by", value: draft.expected_on ? dayLabel(draft.expected_on) : "Not given yet", error: fields.expected_on, onChange: () => onGo("ready") },
    { label: "Note", value: draft.note.trim() || "None", error: fields.note, onChange: () => onGo("note") },
  ];
  return <CheckRows rows={rows} />;
}

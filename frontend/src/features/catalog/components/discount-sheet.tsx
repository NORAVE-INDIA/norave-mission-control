"use client";

import { Boxes, Download, IndianRupee, ListChecks, Percent, Ticket, Tickets, X } from "lucide-react";
import { useRef, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { DateTimeField } from "@/components/shared/date-time-field";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { ApiError, errorMessage } from "@/lib/api/client";

import { type CodeTarget, type DiscountCode, type DiscountInput, useDownloadBatchCodes, useSaveDiscountCode, useSetDiscountCodeActive } from "../api/discounts";
import { NewsPart } from "@/features/news/components/news-bits";
import { formatPaise } from "@/lib/money";

import { codeState, codeUses, exampleLine } from "../lib/discount";
import { PickSizesDialog } from "./pick-sizes-dialog";

type Draft = Omit<DiscountInput, "targets" | "version" | "batch_size"> & { targets: CodeTarget[]; batch_size: number | null };

const BLANK: Draft = {
  code: "", kind: "percent", value: 10, applies_to: "all", targets: [], min_order_rupees: 0, max_uses: null, max_per_person: 1,
  starts_at: null, ends_at: null, first_order_only: false, creator: "", note: "", batch_size: null,
};

const MAKES = [
  { value: "one", label: "One code", icon: Ticket },
  { value: "batch", label: "A batch of codes", icon: Tickets },
] as const;

const KINDS = [
  { value: "percent", label: "Percent off", icon: Percent },
  { value: "flat", label: "Amount off", icon: IndianRupee },
] as const;
const COVERS = [
  { value: "all", label: "Every product", icon: Boxes },
  { value: "chosen", label: "Chosen products", icon: ListChecks },
] as const;

/** The example price for the live line: the first chosen size's price, else a typical piece. */
const TYPICAL = 249900;

function draftOf(c: DiscountCode | null): Draft {
  if (!c) return BLANK;
  return {
    code: c.code, kind: c.kind, value: c.value, applies_to: c.applies_to, targets: c.targets, min_order_rupees: c.min_order_rupees,
    max_uses: c.max_uses, max_per_person: c.max_per_person, starts_at: c.starts_at, ends_at: c.ends_at,
    first_order_only: c.first_order_only, creator: c.creator, note: c.note, batch_size: c.batch_size,
  };
}

/** A whole number box shows nothing for 0, so it can be cleared and typed again; the server says when 0 is not allowed. */
const shown = (n: number) => (n === 0 ? "" : String(n));

function whole(v: string): number {
  const n = Number.parseInt(v.replace(/\D/g, ""), 10);
  return Number.isFinite(n) ? n : 0;
}

type Props = {
  /** The code to edit, or null for a new one (open with a null code). */
  code: DiscountCode | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  editable: boolean;
};

/**
 * One redeem code (Phase 7, step 7a): what it gives, what it covers, the smallest bag, the limits, when it runs, first
 * order only, the creator and a note, with a live example. Saved live; switched off at once; never deleted.
 */
export function DiscountSheet({ code, open, onOpenChange, editable }: Props) {
  const [draft, setDraft] = useState<Draft>(() => draftOf(code));
  const [prices, setPrices] = useState<Record<string, number>>({});
  const [picking, setPicking] = useState(false);
  const save = useSaveDiscountCode();
  // A double click sends one save: the second click lands before the button turns to Saving.
  const saving = useRef(false);
  const toggle = useSetDiscountCodeActive();
  const download = useDownloadBatchCodes();
  // A batch's codes are the start, a dash and 8 letters and numbers (7e2); the start stays as the batch was made.
  const batch = draft.batch_size !== null;
  const madeBatch = Boolean(code?.batch_size);
  const fields = save.error instanceof ApiError ? (save.error.fields ?? {}) : {};
  // Someone else saved first: said in words, since its only field (the current version) is not one on the form.
  const stale = save.error instanceof ApiError && save.error.code === "STALE_VERSION";
  // Changing a field the server refused takes its message away (the rest stay until the next save).
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => {
    if (fields[k] || (k === "targets" && Object.keys(fields).some((f) => f.startsWith("targets")))) save.reset();
    setDraft((d) => ({ ...d, [k]: v }));
  };
  const exampleTarget = draft.targets.find((t) => prices[t.variant_id || t.product_id]);
  const examplePrice = exampleTarget ? prices[exampleTarget.variant_id || exampleTarget.product_id] : TYPICAL;
  const state = code ? codeState(code, new Date()) : null;

  const submit = () => {
    if (saving.current) return;
    saving.current = true;
    const { batch_size: size, ...rest } = draft;
    const body: DiscountInput & { id?: string } = {
      ...rest,
      // How many is read only when a batch is made.
      ...(code ? {} : { batch_size: size }),
      code: draft.code.trim().toUpperCase(),
      targets: draft.applies_to === "chosen" ? draft.targets.map((t) => ({ product_id: t.product_id, variant_id: t.variant_id })) : [],
      version: code?.version ?? 0,
      id: code?.id,
    };
    save.mutate(body, {
      // A saved sheet closes, so it never saves again; after a refusal the next tap may.
      onSuccess: () => onOpenChange(false),
      onError: () => {
        saving.current = false;
      },
    });
  };

  return (
    <DetailSheet
      open={open}
      onOpenChange={(o) => !save.isPending && onOpenChange(o)}
      title={code ? code.code : "New code"}
      description={state ? state.label : "Live as soon as it is saved."}
      footer={
        editable ? (
          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" className="h-11 px-4 sm:h-9" disabled={save.isPending} onClick={submit}>
              {save.isPending ? "Saving" : code ? "Save code" : "Make code"}
            </Button>
            {code ? (
              <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={toggle.isPending} onClick={() => toggle.mutate({ id: code.id, active: !code.active })}>
                {toggle.isPending ? "Saving" : code.active ? "Switch off" : "Switch on"}
              </Button>
            ) : null}
          </div>
        ) : (
          <p className="text-sm text-muted-foreground">Only owners and admins change prices and codes.</p>
        )
      }
    >
      <fieldset disabled={!editable || save.isPending} className="grid gap-5 p-4 sm:p-5">
        {save.error && (stale || !(save.error instanceof ApiError && save.error.fields)) ? (
          <p role="alert" className="text-sm text-danger">{stale ? "Someone else changed this code. Close it and open it again to see their changes." : errorMessage(save.error)}</p>
        ) : null}
        {toggle.error ? <p role="alert" className="text-sm text-danger">{errorMessage(toggle.error)}</p> : null}
        {code ? (
          // How often it was used (Phase 7e): where the dots for a code nearly used up or a creator's use land.
          <NewsPart row={code.id} part="uses" className="grid gap-2 border border-border p-3">
            <p className="text-sm text-foreground">{codeUses(code)}</p>
            <p className="text-xs text-muted-foreground">
              {typeof code.sales_paise === "number" ? `Paid orders with ${madeBatch ? "them" : "it"} came to ${formatPaise(code.sales_paise)}, after refunds.` : "Counted from paid orders, after refunds."}
            </p>
            {madeBatch && editable ? (
              <div className="grid gap-1">
                <Button type="button" variant="outline" className="h-11 w-fit gap-2 px-4 sm:h-9" disabled={download.isPending} onClick={() => download.mutate(code.id)}>
                  <Download aria-hidden strokeWidth={1.5} />
                  {download.isPending ? "Preparing" : "Download the codes"}
                </Button>
                <p className="text-xs text-muted-foreground">A spreadsheet of every code and how often it was used. It asks for a fresh code first, as every download does.</p>
                {download.error ? <p role="alert" className="text-xs text-danger">{errorMessage(download.error)}</p> : null}
              </div>
            ) : null}
          </NewsPart>
        ) : null}
        {!code && editable ? (
          <div className="grid gap-2">
            <ChoiceToggle
              label="Make"
              options={MAKES}
              value={batch ? "batch" : "one"}
              onChange={(v) => setDraft((d) => ({ ...d, batch_size: v === "batch" ? 50 : null, max_uses: v === "batch" ? 1 : null }))}
            />
            {batch ? (
              <FormField id="code-batch" label="How many codes" error={fields.batch_size} hint="Up to 500 at a time. Give one code to one person.">
                <Input {...fieldProps("code-batch", fields.batch_size)} inputMode="numeric" value={shown(draft.batch_size ?? 0)} onChange={(e) => set("batch_size", whole(e.target.value))} className="h-11 w-32 sm:h-9" />
              </FormField>
            ) : null}
          </div>
        ) : null}
        <FormField
          id="code-text"
          label={batch ? "Codes start with" : "Code"}
          error={fields.code}
          hint={
            madeBatch
              ? "A batch keeps the start its codes were made with."
              : batch
                ? `Each code is this, a dash and 8 letters and numbers, like ${draft.code || "DIWALI"}-7KQ3MZP2.`
                : "What shoppers type, like WELCOME10. Letters, numbers and dashes."
          }
        >
          <Input {...fieldProps("code-text", fields.code, true)} value={draft.code} autoComplete="off" spellCheck={false} maxLength={batch ? 15 : 24}
            readOnly={madeBatch} onChange={(e) => set("code", e.target.value.toUpperCase())} className="h-11 font-mono tracking-wide sm:h-9" />
        </FormField>
        <div className="grid gap-2">
          <ChoiceToggle label="What the code gives" options={KINDS} value={draft.kind} onChange={(k) => set("kind", k)} />
          <FormField id="code-value" label={draft.kind === "percent" ? "Percent off" : "Rupees off the order"} error={fields.value}>
            <Input {...fieldProps("code-value", fields.value)} inputMode="numeric" value={shown(draft.value)} onChange={(e) => set("value", whole(e.target.value))} className="h-11 w-32 sm:h-9" />
          </FormField>
          <p className="text-sm text-foreground">{exampleLine(draft, examplePrice, exampleTarget?.product_name ?? "piece")}</p>
        </div>
        <div className="grid gap-2">
          <ChoiceToggle label="What the code covers" options={COVERS} value={draft.applies_to} onChange={(v) => set("applies_to", v)} />
          {fields.targets ? <p role="alert" className="text-xs text-danger">{fields.targets}</p> : null}
          {draft.applies_to === "chosen" ? (
            <div className="grid gap-2">
              {draft.targets.length === 0 ? <p className="text-sm text-muted-foreground">No product chosen yet.</p> : null}
              <ul className="grid gap-1" aria-label="What the code covers">
                {draft.targets.map((t, i) => (
                  <li key={`${t.product_id}:${t.variant_id}`} className="flex min-h-11 items-center justify-between gap-2 border-b border-border text-sm last:border-b-0 sm:min-h-9">
                    <span>
                      {t.product_name || "A product"}
                      <span className="text-muted-foreground">{t.variant_id ? `, ${t.variant_label}` : ", every size"}</span>
                      {fields[`targets.${i}`] ? <span className="block text-xs text-danger">{fields[`targets.${i}`]}</span> : null}
                    </span>
                    {editable ? (
                      <Button type="button" variant="ghost" className="size-11 sm:size-8" aria-label={`Remove ${t.product_name}${t.variant_id ? ` ${t.variant_label}` : ""}`}
                        onClick={() => set("targets", draft.targets.filter((_, j) => j !== i))}>
                        <X aria-hidden strokeWidth={1.5} />
                      </Button>
                    ) : null}
                  </li>
                ))}
              </ul>
              {editable ? (
                <Button type="button" variant="outline" className="h-11 w-fit px-4 sm:h-9" onClick={() => setPicking(true)}>Choose products</Button>
              ) : null}
            </div>
          ) : null}
        </div>
        <div className="grid gap-4 sm:grid-cols-3">
          <FormField id="code-min" label="Smallest bag (₹)" error={fields.min_order_rupees} hint="0 for any bag.">
            <Input {...fieldProps("code-min", fields.min_order_rupees, true)} inputMode="numeric" value={shown(draft.min_order_rupees)} placeholder="0" onChange={(e) => set("min_order_rupees", whole(e.target.value))} className="h-11 sm:h-9" />
          </FormField>
          <FormField id="code-uses" label={batch ? "Uses for each code" : "Uses in all"} error={fields.max_uses} hint={batch ? "1 so each code is used once." : "Empty for no limit."}>
            <Input {...fieldProps("code-uses", fields.max_uses, true)} inputMode="numeric" value={draft.max_uses === null ? "" : String(draft.max_uses)}
              onChange={(e) => set("max_uses", e.target.value.trim() === "" ? null : whole(e.target.value))} className="h-11 sm:h-9" />
          </FormField>
          <FormField id="code-each" label="Uses for each person" error={fields.max_per_person}>
            <Input {...fieldProps("code-each", fields.max_per_person)} inputMode="numeric" value={shown(draft.max_per_person)} onChange={(e) => set("max_per_person", whole(e.target.value))} className="h-11 sm:h-9" />
          </FormField>
        </div>
        <WhenField label="Starts later" value={draft.starts_at} onChange={(v) => set("starts_at", v)} />
        <WhenField label="Ends" value={draft.ends_at} onChange={(v) => set("ends_at", v)} error={fields.ends_at} />
        <label className="flex min-h-11 items-center justify-between gap-3 text-sm">
          First order only
          <Switch checked={draft.first_order_only} onCheckedChange={(v) => set("first_order_only", v)} />
        </label>
        <FormField id="code-creator" label="Creator" error={fields.creator} hint="Whose code it is, so their sales are counted. Leave empty for the house.">
          <Input {...fieldProps("code-creator", fields.creator, true)} value={draft.creator} maxLength={60} onChange={(e) => set("creator", e.target.value)} className="h-11 sm:h-9" />
        </FormField>
        <FormField id="code-note" label="Note for the team" error={fields.note}>
          <Textarea {...fieldProps("code-note", fields.note)} value={draft.note} maxLength={400} onChange={(e) => set("note", e.target.value)} rows={2} />
        </FormField>
        {code ? <p className="text-xs text-muted-foreground">Last changed by {code.updated_by_name}.</p> : null}
      </fieldset>
      <PickSizesDialog
        open={picking}
        onOpenChange={setPicking}
        chosen={draft.targets}
        onPick={(t, price) => {
          // A whole product covers its sizes, so its single sizes go when it is added.
          if (fields.targets) save.reset();
          setDraft((d) => ({ ...d, targets: [...d.targets.filter((x) => !(t.variant_id === "" && x.product_id === t.product_id)), t] }));
          setPrices((p) => ({ ...p, [t.variant_id || t.product_id]: price }));
        }}
      />
    </DetailSheet>
  );
}

/** An optional moment: a switch, and the date and time once it is on. */
function WhenField({ label, value, onChange, error }: { label: string; value: string | null; onChange: (v: string | null) => void; error?: string }) {
  return (
    <div className="grid gap-2">
      <label className="flex min-h-11 items-center justify-between gap-3 text-sm">
        {label}
        <Switch checked={value !== null} onCheckedChange={(on) => onChange(on ? new Date(Date.now() + 3600_000).toISOString() : null)} />
      </label>
      {value !== null ? <DateTimeField label={label} value={value} onChange={onChange} invalid={Boolean(error)} /> : null}
      {error ? <p role="alert" className="text-xs text-danger">{error}</p> : null}
    </div>
  );
}

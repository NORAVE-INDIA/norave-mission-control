"use client";

import { Building2, Circle, Split, User } from "lucide-react";
import { useRef, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { DateField, dayLabel, todayIst } from "@/components/shared/date-field";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { PriceInput } from "@/components/shared/price-input";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { NewsPart } from "@/features/news/components/news-bits";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatPaise, paiseToInput } from "@/lib/money";
import { cn } from "@/lib/utils";

import { type Expense, type ExpenseInput, type ExpenseList, type SplitMode, type WaitingBill, useDeleteExpense, useSaveExpense } from "../api/expenses";
import { shareWords } from "../api/partners";
import { PAY_MODES, type SplitPerson, amountWeights, gstOf } from "../lib/expense";
import { creditWords } from "../lib/credit";
import { ExpenseBills } from "./expense-bills";
import { ExpensePurchase } from "./expense-purchase";
import { ExpenseSplit, typedValues } from "./expense-split";

type Draft = {
  expense_date: string;
  bill_date: string;
  vendor_name: string;
  vendor_gstin: string;
  vendor_id: string;
  bill_number: string;
  category_id: string;
  description: string;
  payment_mode: string;
  paid_by: "company" | "partner";
  paid_by_partner: string;
  total: number | null;
  hasGst: boolean;
  gstKind: "within" | "other";
  taxable: number | null;
  cgst: number | null;
  sgst: number | null;
  igst: number | null;
  reverse_charge: boolean;
  split_mode: SplitMode;
  typed: Record<string, string>;
  notes: string;
  purchase_order_id: string;
  purchase_part: "goods" | "extra";
};

const PAID_BY = [
  { value: "company", label: "The company", icon: Building2 },
  { value: "partner", label: "A partner", icon: User },
] as const;
const GST_KINDS = [
  { value: "within", label: "CGST and SGST", icon: Split },
  { value: "other", label: "IGST", icon: Circle },
] as const;

function typedOf(x: Expense): Record<string, string> {
  if (x.split_mode === "shares") return {};
  return Object.fromEntries(x.shares.map((s) => [s.partner_id, x.split_mode === "percent" ? String(s.weight / 100) : paiseToInput(s.amount_paise)]));
}

function draftOf(x: Expense | null, list: ExpenseList): Draft {
  if (!x) {
    // A partner adding a cost most likely paid it themselves.
    const me = list.partners.find((p) => p.me);
    return {
      expense_date: todayIst(), bill_date: "", vendor_name: "", vendor_gstin: "", vendor_id: "", bill_number: "", category_id: "", description: "",
      payment_mode: "upi", paid_by: me ? "partner" : "company", paid_by_partner: me?.id ?? "", total: null, hasGst: false, gstKind: "within",
      taxable: null, cgst: null, sgst: null, igst: null, reverse_charge: false, split_mode: "shares", typed: {}, notes: "",
      purchase_order_id: "", purchase_part: "goods",
    };
  }
  return {
    expense_date: x.expense_date, bill_date: x.bill_date, vendor_name: x.vendor_name, vendor_gstin: x.vendor_gstin, vendor_id: x.vendor_id, bill_number: x.bill_number,
    category_id: x.category_id, description: x.description, payment_mode: x.payment_mode, paid_by: x.paid_by, paid_by_partner: x.paid_by_partner,
    total: x.total_paise, hasGst: x.taxable_paise > 0 || Boolean(x.vendor_gstin || x.bill_number || x.bill_date) || gstOf(x) > 0, gstKind: x.igst_paise > 0 ? "other" : "within", taxable: x.taxable_paise || null,
    cgst: x.cgst_paise || null, sgst: x.sgst_paise || null, igst: x.igst_paise || null, reverse_charge: x.reverse_charge, split_mode: x.split_mode,
    typed: typedOf(x), notes: x.notes, purchase_order_id: x.purchase_order_id, purchase_part: x.purchase_part === "extra" ? "extra" : "goods",
  };
}

/** The categories to pick from; an expense in a category archived since keeps its own. */
/** The vendors to pick from (Phase 11a): none (the name typed), the active ones, and this expense's own if switched off since. */
function vendorsFor(x: Expense | null, list: ExpenseList) {
  const items = [{ value: "", label: "None, type the name" }, ...list.vendors.map((v) => ({ value: v.id, label: v.name, description: v.gstin || undefined }))];
  if (x?.vendor_id && !list.vendors.some((v) => v.id === x.vendor_id)) items.push({ value: x.vendor_id, label: x.vendor_name, description: "Switched off since" });
  return items;
}

function categoriesFor(x: Expense | null, list: ExpenseList) {
  const items = list.categories.map((c) => ({ value: c.id, label: c.name, description: c.input_credit === "blocked" ? "Its GST is not claimed back" : "Its GST may be claimed back" }));
  if (x && !items.some((c) => c.value === x.category_id)) items.push({ value: x.category_id, label: x.category_name, description: "No longer offered for new expenses" });
  return items;
}

/** Who a split is between: a new expense splits between today's partners, a saved one between the partners it was saved with. */
function peopleOf(x: Expense | null, list: ExpenseList): SplitPerson[] {
  if (x) {
    // One first split by amounts splits again by those amounts' proportions, scaled as the server scales them.
    const weights = x.split_mode === "amount" ? amountWeights(x.shares.map((s) => s.weight)) : x.shares.map((s) => s.weight);
    return x.shares.map((s, i) => ({ id: s.partner_id, name: s.name, weight: weights[i] }));
  }
  return list.partners.map((p) => ({ id: p.id, name: p.name, weight: list.equal ? 1 : p.share_bp }));
}

function sharesNoteOf(x: Expense | null, list: ExpenseList): string {
  if (x) return "By the shares it was first saved with. Changing the partners later never moves an expense already saved.";
  if (list.equal) return "Equally between the partners, as set on Partners.";
  return `By the shares set on Partners: ${list.partners.map((p) => `${p.name} ${shareWords(p.share_bp)}`).join(", ")}.`;
}

/** Why the form is only for reading, in plain words. */
function readOnlyReason(x: Expense): string {
  if (x.status === "deleted") return `Deleted by ${x.deleted_by_name ?? "someone"}${x.deleted_at ? ` on ${dayLabel(x.deleted_at.slice(0, 10))}` : ""}: ${x.delete_reason ?? ""}`;
  return "Only the person who added or paid it, or an owner, admin or finance, changes this expense.";
}

type Props = {
  /** The expense to edit, or null for a new one. */
  expense: Expense | null;
  list: ExpenseList;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Opens another expense, the one a bill is already saved as. */
  onOpenOther: (id: string) => void;
  /** What Quick add (9e1) already has, for a new expense opened with More details. */
  start?: QuickStart;
};

/** The fields Quick add fills (and Scan a bill reads), carried into the full form with any bill already added. */
export type QuickStart = Partial<Pick<Draft, "expense_date" | "vendor_name" | "vendor_gstin" | "vendor_id" | "category_id" | "description" | "payment_mode" | "paid_by" | "paid_by_partner" | "total" | "hasGst" | "gstKind" | "taxable" | "cgst" | "sgst" | "igst" | "bill_number" | "bill_date">> & { bills?: WaitingBill[] };

/**
 * One expense (Phase 9b): when, who was paid, the bill's GST, who paid it and how it splits between the partners, with
 * each part shown as it will be saved. A partner without money rights changes only the expenses they added or paid.
 */
export function ExpenseSheet({ expense, list, open, onOpenChange, onOpenOther, start }: Props) {
  const [draft, setDraft] = useState<Draft>(() => {
    const fields: QuickStart = { ...start };
    delete fields.bills;
    return { ...draftOf(expense, list), ...(expense ? {} : fields) };
  });
  const [deleting, setDeleting] = useState(false);
  const [reason, setReason] = useState("");
  // Bills added for this save (checked and waiting) and saved bills to take off (9c).
  const [addedBills, setAddedBills] = useState<WaitingBill[]>(() => (expense ? [] : (start?.bills ?? [])));
  const [removedBills, setRemovedBills] = useState<string[]>([]);
  // A bill still being added holds the save, so it is never saved without it.
  const [billsBusy, setBillsBusy] = useState(false);
  // The version first read: a background refresh of the expense never lets a save go over someone else's change.
  const [baseVersion] = useState(expense?.version ?? 0);
  const save = useSaveExpense();
  const remove = useDeleteExpense();
  // A double tap sends one save: the second lands before the button says Saving.
  const sending = useRef(false);
  const editable = expense ? expense.can_change && expense.status === "recorded" : true;
  const err = save.error instanceof ApiError ? save.error : null;
  const fields = err?.fields ?? {};
  const duplicate = err?.code === "DUPLICATE_BILL" ? (fields.other_id ?? "") : null;
  const people = peopleOf(expense, list);
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => {
    if (save.error) save.reset();
    setDraft((d) => ({ ...d, [k]: v }));
  };
  const total = draft.total ?? 0;
  const parts = draft.hasGst ? (draft.taxable ?? 0) + gstOf({ cgst_paise: draft.cgst ?? 0, sgst_paise: draft.sgst ?? 0, igst_paise: draft.igst ?? 0, cess_paise: expense?.cess_paise ?? 0 }) : 0;
  const payers = [...list.partners.map((p) => ({ value: p.id, label: p.name }))];
  // An expense paid by someone who is no longer a partner keeps them as the payer.
  if (expense?.paid_by_partner && !payers.some((p) => p.value === expense.paid_by_partner)) payers.push({ value: expense.paid_by_partner, label: expense.paid_by_name });

  const submit = (confirm = false) => {
    if (sending.current) return;
    const values = draft.split_mode === "shares" ? {} : typedValues(draft.split_mode, draft.typed);
    // A percent or amount that is not one is said under the split already; nothing is sent.
    if (values === null) return;
    sending.current = true;
    const within = draft.gstKind === "within";
    const body: ExpenseInput & { id?: string } = {
      id: expense?.id,
      version: baseVersion,
      // The partners the form shows now, so a split read before the partners changed is refused, never saved.
      partner_revision: list.revision,
      expense_date: draft.expense_date,
      // A bill without GST sends none of the GST bill's details, even ones typed before the switch went off.
      bill_date: draft.hasGst ? draft.bill_date : "",
      vendor_name: draft.vendor_name,
      vendor_gstin: draft.hasGst ? draft.vendor_gstin.trim().toUpperCase() : "",
      vendor_id: draft.vendor_id,
      bill_number: draft.hasGst ? draft.bill_number : "",
      category_id: draft.category_id,
      description: draft.description,
      payment_mode: draft.payment_mode,
      paid_by: draft.paid_by,
      paid_by_partner: draft.paid_by === "partner" ? draft.paid_by_partner : "",
      taxable_paise: draft.hasGst ? (draft.taxable ?? 0) : 0,
      cgst_paise: draft.hasGst && within ? (draft.cgst ?? 0) : 0,
      sgst_paise: draft.hasGst && within ? (draft.sgst ?? 0) : 0,
      igst_paise: draft.hasGst && !within ? (draft.igst ?? 0) : 0,
      cess_paise: draft.hasGst ? (expense?.cess_paise ?? 0) : 0,
      total_paise: total,
      place_of_supply: expense?.place_of_supply ?? "",
      reverse_charge: draft.hasGst && draft.reverse_charge,
      // Empty: the category decides whether its GST may be claimed back.
      input_credit: "",
      split_mode: draft.split_mode,
      split: draft.split_mode === "shares" ? [] : people.map((p) => ({ partner_id: p.id, value: values[p.id] ?? 0 })),
      notes: draft.notes,
      confirm_duplicate: confirm,
      add_bills: addedBills.map((b) => b.id),
      remove_bills: removedBills,
      // Only people who see purchase orders send the order; for anyone else the expense keeps what it had.
      ...(list.purchase_orders !== null ? { purchase_order_id: draft.purchase_order_id, purchase_part: draft.purchase_order_id ? draft.purchase_part : "" } : {}),
    };
    save.mutate(body, {
      onSuccess: () => onOpenChange(false),
      onError: () => {
        sending.current = false;
      },
    });
  };

  // A refusal on a field the form does not show (or no field at all) is said at the top, never lost.
  const shown = new Set(["expense_date", "category_id", "vendor_id", "vendor_name", "description", "total_paise", "payment_mode", "split", "split_mode", "notes", "bills", "purchase_order_id", "purchase_part"]);
  if (draft.paid_by === "partner") shown.add("paid_by_partner");
  if (draft.hasGst) for (const f of ["vendor_gstin", "bill_number", "bill_date", "taxable_paise", ...(draft.gstKind === "within" ? ["cgst_paise", "sgst_paise"] : ["igst_paise"])]) shown.add(f);
  const general = err && !duplicate && (err.code === "PARTNERS_CHANGED" || err.code === "STALE_VERSION" || !Object.keys(fields).some((f) => shown.has(f)));
  return (
    <DetailSheet
      open={open}
      onOpenChange={(o) => !save.isPending && !remove.isPending && onOpenChange(o)}
      title={expense ? expense.vendor_name : "New expense"}
      description={expense ? `${dayLabel(expense.expense_date)}, ${formatPaise(expense.total_paise)}${expense.status === "deleted" ? ", deleted" : ""}` : "Split between the partners when saved."}
      footer={
        editable ? (
          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" className="h-11 px-4 sm:h-9" disabled={save.isPending || billsBusy} onClick={() => submit()}>
              {save.isPending ? "Saving" : billsBusy ? "Adding the bill" : expense ? "Save expense" : "Add expense"}
            </Button>
            {expense ? (
              <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={save.isPending} onClick={() => setDeleting(true)}>
                Delete
              </Button>
            ) : null}
          </div>
        ) : (
          <p className="text-sm text-muted-foreground">{expense ? readOnlyReason(expense) : ""}</p>
        )
      }
    >
      <fieldset disabled={!editable || save.isPending} className="grid gap-5 p-4 sm:p-5">
        {general ? (
          <p role="alert" className="text-sm text-danger">
            {err?.code === "PARTNERS_CHANGED" ? "The partners' shares changed since this opened. The split below now uses the new shares, so check it and save again." : errorMessage(err)}
          </p>
        ) : null}
        {duplicate !== null ? (
          <div role="alert" className="grid gap-2 border border-border p-3 text-sm">
            <p>This bill is already in Expenses, with the same GSTIN and bill number.</p>
            <div className="flex flex-wrap gap-2">
              <Button type="button" className="h-11 px-4 sm:h-9" onClick={() => submit(true)}>
                Save it again anyway
              </Button>
              {duplicate ? (
                <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => onOpenOther(duplicate)}>
                  Open the one saved
                </Button>
              ) : null}
            </div>
          </div>
        ) : null}
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id="exp-date" label="Day the money went out" error={fields.expense_date}>
            <DateField id="exp-date" label="Day the money went out" value={draft.expense_date} max={todayIst()} onChange={(v) => set("expense_date", v)} invalid={Boolean(fields.expense_date)} />
          </FormField>
          <FormField id="exp-cat" label="Category" error={fields.category_id}>
            <PxSelect
              id="exp-cat"
              value={draft.category_id}
              onChange={(v) => set("category_id", v)}
              placeholder="Choose a category"
              invalid={Boolean(fields.category_id)}
              items={categoriesFor(expense, list)}
              className="h-11 sm:h-9"
            />
          </FormField>
        </div>
        <div className={cn("grid gap-4", (list.vendors.length > 0 || draft.vendor_id) && "sm:grid-cols-2")}>
          {list.vendors.length > 0 || draft.vendor_id ? (
            <FormField id="exp-vendor-pick" label="Vendor" error={fields.vendor_id} hint="Fills the name and GSTIN.">
              <PxSelect
                id="exp-vendor-pick"
                value={draft.vendor_id}
                onChange={(v) => {
                  const picked = list.vendors.find((x) => x.id === v);
                  if (save.error) save.reset();
                  setDraft((d) => (picked ? { ...d, vendor_id: v, vendor_name: picked.name, vendor_gstin: picked.gstin || d.vendor_gstin } : { ...d, vendor_id: v }));
                }}
                invalid={Boolean(fields.vendor_id)}
                items={vendorsFor(expense, list)}
                className="h-11 sm:h-9"
              />
            </FormField>
          ) : null}
          <FormField id="exp-vendor" label="Who was paid" error={fields.vendor_name}>
            <Input {...fieldProps("exp-vendor", fields.vendor_name)} value={draft.vendor_name} maxLength={120} autoComplete="off" onChange={(e) => {
              // Another name typed is another payee: the picked vendor no longer applies.
              if (save.error) save.reset();
              const name = e.target.value;
              setDraft((d) => ({ ...d, vendor_name: name, vendor_id: "" }));
            }} className="h-11 sm:h-9" />
          </FormField>
        </div>
        <FormField id="exp-desc" label="What it was for" error={fields.description}>
          <Input {...fieldProps("exp-desc", fields.description)} value={draft.description} maxLength={300} onChange={(e) => set("description", e.target.value)} className="h-11 sm:h-9" />
        </FormField>
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id="exp-total" label="Amount paid" error={fields.total_paise}>
            <PriceInput id="exp-total" value={draft.total} onChange={(v) => set("total", v)} aria-invalid={fields.total_paise ? true : undefined} className="h-11 sm:h-9" />
          </FormField>
          <FormField id="exp-mode" label="Paid with" error={fields.payment_mode} className="sm:col-span-2">
            <ChoiceToggle label="Paid with" options={PAY_MODES} value={draft.payment_mode} onChange={(v) => set("payment_mode", v)} describedBy={fields.payment_mode ? "exp-mode-error" : undefined} className="grid-cols-2 sm:grid-cols-3" />
          </FormField>
        </div>
        <div className="grid gap-2">
          {/* Seen above the choice; the choice itself is named for screen readers. */}
          <p aria-hidden className="text-sm">Who paid</p>
          <ChoiceToggle label="Who paid" options={PAID_BY} value={draft.paid_by} onChange={(v) => set("paid_by", v)} />
          {draft.paid_by === "partner" ? (
            <FormField id="exp-payer" label="The partner who paid" error={fields.paid_by_partner} hint="What they paid is owed back to them by the others.">
              <PxSelect id="exp-payer" value={draft.paid_by_partner} onChange={(v) => set("paid_by_partner", v)} items={payers} placeholder="Choose the partner" invalid={Boolean(fields.paid_by_partner)} className="h-11 sm:h-9" />
            </FormField>
          ) : null}
        </div>
        <div className="grid gap-3 border-t border-border pt-4">
          <label className="flex min-h-11 items-center justify-between gap-3 text-sm">
            The bill shows GST
            {/* The switch does not follow the fieldset, so it is locked here too. */}
            <Switch checked={draft.hasGst} disabled={!editable || save.isPending} onCheckedChange={(v) => set("hasGst", v)} />
          </label>
          {draft.hasGst ? (
            <>
              <div className="grid gap-4 sm:grid-cols-2">
                <FormField id="exp-gstin" label="Seller's GSTIN" error={fields.vendor_gstin} hint="On the bill, 15 letters and numbers.">
                  <Input {...fieldProps("exp-gstin", fields.vendor_gstin, true)} value={draft.vendor_gstin} maxLength={15} autoComplete="off" spellCheck={false}
                    onChange={(e) => set("vendor_gstin", e.target.value.toUpperCase())} className="h-11 font-mono tracking-wide sm:h-9" />
                </FormField>
                <FormField id="exp-bill" label="Bill number" error={fields.bill_number}>
                  <Input {...fieldProps("exp-bill", fields.bill_number)} value={draft.bill_number} maxLength={40} autoComplete="off" onChange={(e) => set("bill_number", e.target.value)} className="h-11 sm:h-9" />
                </FormField>
              </div>
              <FormField id="exp-billdate" label="Date on the bill" error={fields.bill_date}>
                <DateField id="exp-billdate" label="Date on the bill" value={draft.bill_date} max={todayIst()} clearable placeholder="Same day" onChange={(v) => set("bill_date", v)} invalid={Boolean(fields.bill_date)} />
              </FormField>
              <div className="grid gap-2">
                <p aria-hidden className="text-sm">The bill&apos;s GST</p>
                <ChoiceToggle label="The bill's GST" options={GST_KINDS} value={draft.gstKind} onChange={(v) => set("gstKind", v)} />
              </div>
              <div className="grid gap-4 sm:grid-cols-3">
                <FormField id="exp-taxable" label="Taxable value" error={fields.taxable_paise}>
                  <PriceInput id="exp-taxable" value={draft.taxable} onChange={(v) => set("taxable", v)} className="h-11 sm:h-9" />
                </FormField>
                {draft.gstKind === "within" ? (
                  <>
                    <FormField id="exp-cgst" label="CGST" error={fields.cgst_paise}>
                      <PriceInput id="exp-cgst" value={draft.cgst} onChange={(v) => set("cgst", v)} className="h-11 sm:h-9" />
                    </FormField>
                    <FormField id="exp-sgst" label="SGST" error={fields.sgst_paise}>
                      <PriceInput id="exp-sgst" value={draft.sgst} onChange={(v) => set("sgst", v)} className="h-11 sm:h-9" />
                    </FormField>
                  </>
                ) : (
                  <FormField id="exp-igst" label="IGST" error={fields.igst_paise}>
                    <PriceInput id="exp-igst" value={draft.igst} onChange={(v) => set("igst", v)} className="h-11 sm:h-9" />
                  </FormField>
                )}
              </div>
              {parts > 0 ? (
                <p className={Math.abs(parts - total) > 100 ? "text-xs text-danger" : "text-xs text-muted-foreground"}>
                  The bill adds to {formatPaise(parts)}{Math.abs(parts - total) > 100 ? `, not the ${formatPaise(total)} paid.` : "."}
                </p>
              ) : null}
              <label className="flex min-h-11 items-center justify-between gap-3 text-sm">
                <span className="grid gap-0.5">
                  Reverse charge
                  <span className="text-xs text-muted-foreground">We pay this bill&apos;s GST ourselves, not the seller.</span>
                </span>
                <Switch checked={draft.reverse_charge} disabled={!editable || save.isPending} onCheckedChange={(v) => set("reverse_charge", v)} />
              </label>
            </>
          ) : null}
          {/* Where its credit stands as saved (11d); owners, admins and finance mark it under Input credit. */}
          {expense?.credit.state ? (
            <p className="text-xs text-muted-foreground">
              <span className="text-foreground">Input credit: {creditWords(expense.credit).label}.</span> {creditWords(expense.credit).hint}
            </p>
          ) : null}
        </div>
        {list.purchase_orders !== null || expense?.purchase_order_number ? (
          <div className="border-t border-border pt-4">
            <ExpensePurchase
              expense={expense}
              picks={list.purchase_orders}
              orderId={draft.purchase_order_id}
              part={draft.purchase_part}
              errors={fields}
              disabled={!editable || save.isPending}
              onOrder={(v) => set("purchase_order_id", v)}
              onPart={(v) => set("purchase_part", v)}
            />
          </div>
        ) : null}
        <NewsPart row={expense?.id ?? ""} part="split" className="border-t border-border pt-4">
          <ExpenseSplit
            total={total}
            mode={draft.split_mode}
            onMode={(m) => {
              if (save.error) save.reset();
              setDraft((d) => ({ ...d, split_mode: m, typed: m === d.split_mode ? d.typed : {} }));
            }}
            people={people}
            sharesNote={sharesNoteOf(expense, list)}
            typed={draft.typed}
            onTyped={(id, text) => set("typed", { ...draft.typed, [id]: text })}
            error={fields.split || fields.split_mode}
            disabled={!editable || save.isPending}
          />
        </NewsPart>
        <div className="border-t border-border pt-4">
          <ExpenseBills
            expenseId={expense?.id ?? null}
            saved={expense?.bills ?? []}
            added={addedBills}
            removed={removedBills}
            onAdd={(b) => {
              if (save.error) save.reset();
              setAddedBills((all) => [...all, b]);
            }}
            onDropAdded={(id) => setAddedBills((all) => all.filter((b) => b.id !== id))}
            onToggleRemove={(id) => setRemovedBills((all) => (all.includes(id) ? all.filter((x) => x !== id) : [...all, id]))}
            onOpenOther={onOpenOther}
            onBusy={setBillsBusy}
            editable={editable}
            disabled={!editable || save.isPending}
            error={fields.bills}
          />
        </div>
        <FormField id="exp-notes" label="Note for the partners" error={fields.notes}>
          <Textarea {...fieldProps("exp-notes", fields.notes)} value={draft.notes} maxLength={500} rows={2} onChange={(e) => set("notes", e.target.value)} />
        </FormField>
        {expense ? (
          <p className="text-xs text-muted-foreground">
            Added by {expense.created_by_name}
            {expense.updated_by_name && expense.version > 1 ? `, last changed by ${expense.updated_by_name}` : ""}.
          </p>
        ) : null}
      </fieldset>
      {expense ? (
        <ConfirmDialog
          open={deleting}
          onOpenChange={(o) => {
            if (remove.isPending) return;
            setDeleting(o);
            if (!o) {
              remove.reset();
              setReason("");
            }
          }}
          title="Delete this expense?"
          description="It leaves the list and every sum, and stays readable with the reason, so the books keep it."
          confirmLabel="Delete expense"
          pendingLabel="Deleting"
          pending={remove.isPending}
          submitDisabled={reason.trim() === ""}
          destructive
          error={remove.error ? errorMessage(remove.error) : null}
          onConfirm={() =>
            remove.mutate(
              { id: expense.id, reason: reason.trim() },
              {
                onSuccess: () => {
                  setDeleting(false);
                  onOpenChange(false);
                },
              },
            )
          }
        >
          <FormField id="exp-reason" label="Why it is deleted" hint="For example: entered twice, or entered by mistake.">
            <Textarea {...fieldProps("exp-reason", undefined, true)} value={reason} maxLength={300} rows={2} onChange={(e) => setReason(e.target.value)} />
          </FormField>
        </ConfirmDialog>
      ) : null}
    </DetailSheet>
  );
}

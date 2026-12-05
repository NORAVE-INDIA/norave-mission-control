"use client";

import { Factory, History, Tag } from "lucide-react";
import { useRef, useState } from "react";

import { DateField, todayIst } from "@/components/shared/date-field";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { PriceInput } from "@/components/shared/price-input";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";

import { type Expense, type ExpenseInput, type ExpenseList, useSaveExpense } from "../api/expenses";
import { PAY_MODES } from "../lib/expense";
import { type Payee, guessCategory, lastCategoryOf, matchPayees, usualCategories } from "../lib/quick-add";
import type { QuickStart } from "./expense-sheet";

const COMPANY = "company";

/** "Split equally between Simran, Harman and Akashdeep", or by their shares. */
function splitLine(list: ExpenseList): string {
  const names = list.partners.map((p) => (p.me ? "you" : p.name));
  const people = names.length > 1 ? `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}` : (names[0] ?? "");
  return list.equal ? `Split equally between ${people}.` : `Split between ${people} by their shares.`;
}

function PayeeChip({ p, onPick }: { p: Payee; onPick: (p: Payee) => void }) {
  const Icon = p.vendorId ? Factory : History;
  return (
    <li>
      <Button type="button" variant="outline" className="h-11 max-w-56 gap-2 px-3 sm:h-8" onClick={() => onPick(p)}>
        <Icon aria-hidden strokeWidth={1.5} />
        <span className="truncate">{p.name}</span>
      </Button>
    </li>
  );
}

type Props = {
  list: ExpenseList;
  onClose: () => void;
  /** The expense just added, for the Added note and its Change. */
  onAdded: (x: Expense) => void;
  /** The full form, with everything typed so far. */
  onMore: (start: QuickStart) => void;
};

/**
 * Quick add (Phase 9e1): an expense in two fields, the amount and who was paid, the way Splitwise and Spliit add one.
 * Everything else is filled and shown as small choices: today, paid by you (the company when you are not a partner),
 * the payee's last category or one guessed from the words, the way you paid last, split by the partners' shares.
 * More details opens the full form with all of it.
 */
export function QuickAddSheet({ list, onClose, onAdded, onMore }: Props) {
  const me = list.partners.find((p) => p.me);
  const [total, setTotal] = useState<number | null>(null);
  const [name, setName] = useState("");
  const [vendorId, setVendorId] = useState("");
  const [gstin, setGstin] = useState("");
  const [category, setCategory] = useState("");
  // Once the category is chosen by hand, typing the name no longer changes it.
  const [categoryChosen, setCategoryChosen] = useState(false);
  const [payer, setPayer] = useState(me?.id ?? COMPANY);
  const [payMode, setPayMode] = useState(list.recent.payment_mode || "upi");
  const [day, setDay] = useState(todayIst());
  const [local, setLocal] = useState<Record<string, string>>({});
  const save = useSaveExpense();
  const sending = useRef(false);
  const payeeInput = useRef<HTMLInputElement>(null);
  const err = save.error instanceof ApiError ? save.error : null;
  const fields: Record<string, string | undefined> = { ...(err?.fields ?? {}), ...local };
  const shown = ["total_paise", "vendor_name", "vendor_id", "category_id", "expense_date", "paid_by_partner", "payment_mode"];
  const general = err && (err.code === "PARTNERS_CHANGED" || !Object.keys(err.fields ?? {}).some((f) => shown.includes(f)));
  const payees = matchPayees(name, list);
  const usual = category ? [] : usualCategories(list);

  const touched = () => {
    if (save.error) save.reset();
    if (Object.keys(local).length) setLocal({});
  };
  const chooseCategory = (id: string) => {
    touched();
    setCategory(id);
    setCategoryChosen(true);
  };
  const typeName = (v: string) => {
    touched();
    setName(v);
    setVendorId("");
    setGstin("");
    // A guess only replaces the category when there is one: editing a letter never empties it.
    const guess = lastCategoryOf(v, "", list) || guessCategory(v, list.categories);
    if (!categoryChosen && guess) setCategory(guess);
  };
  const pick = (p: Payee) => {
    touched();
    setName(p.name);
    setVendorId(p.vendorId);
    setGstin(p.gstin);
    const guess = p.categoryId || lastCategoryOf(p.name, p.vendorId, list) || guessCategory(p.name, list.categories);
    if (!categoryChosen && guess) setCategory(guess);
    // The chip tapped goes away (its name is typed now), so focus returns to the field.
    payeeInput.current?.focus();
  };
  const start = (): QuickStart => ({
    total, vendor_name: name, vendor_id: vendorId, vendor_gstin: gstin, category_id: category, expense_date: day, payment_mode: payMode,
    paid_by: payer === COMPANY ? "company" : "partner", paid_by_partner: payer === COMPANY ? "" : payer,
  });

  const submit = (e?: React.FormEvent) => {
    e?.preventDefault();
    if (sending.current) return;
    const bad: Record<string, string> = {};
    if (!total || total <= 0) bad.total_paise = "Write how much was paid.";
    if (!name.trim()) bad.vendor_name = "Write who was paid.";
    if (!category) bad.category_id = "Choose a category.";
    if (Object.keys(bad).length) {
      setLocal(bad);
      return;
    }
    sending.current = true;
    const body: ExpenseInput = {
      version: 0, partner_revision: list.revision, expense_date: day, bill_date: "", vendor_name: name.trim(), vendor_gstin: "", vendor_id: vendorId,
      bill_number: "", category_id: category, description: "", payment_mode: payMode, paid_by: payer === COMPANY ? "company" : "partner",
      paid_by_partner: payer === COMPANY ? "" : payer, taxable_paise: 0, cgst_paise: 0, sgst_paise: 0, igst_paise: 0, cess_paise: 0,
      total_paise: total ?? 0, place_of_supply: "", reverse_charge: false, input_credit: "", split_mode: "shares", split: [], notes: "",
      confirm_duplicate: false, add_bills: [], remove_bills: [],
    };
    save.mutate(body, {
      onSuccess: (x) => onAdded(x),
      onError: () => {
        sending.current = false;
      },
    });
  };

  return (
    <DetailSheet
      open
      onOpenChange={(o) => !o && !save.isPending && onClose()}
      title="New expense"
      description={list.partners.length ? splitLine(list) : "Split between the partners when saved."}
      footer={
        <div className="flex w-full flex-wrap items-center gap-2">
          <Button type="submit" form="quick-add" className="h-11 px-4 sm:h-9" disabled={save.isPending}>
            {save.isPending ? "Saving" : "Add expense"}
          </Button>
          <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={save.isPending} onClick={() => onMore(start())}>
            More details
          </Button>
        </div>
      }
    >
      <form id="quick-add" onSubmit={submit} noValidate>
        <fieldset disabled={save.isPending} className="grid gap-5 p-4 sm:p-5">
          {general ? (
            <p role="alert" className="text-sm text-danger">
              {err?.code === "PARTNERS_CHANGED" ? "The partners' shares changed since this opened. Add it again and it splits by the new shares." : errorMessage(err)}
            </p>
          ) : null}
          <FormField id="qa-amount" label="How much" error={fields.total_paise}>
            <PriceInput id="qa-amount" autoFocus value={total} onChange={(v) => { touched(); setTotal(v); }}
              aria-invalid={fields.total_paise ? true : undefined} className="h-14 font-display text-2xl tabular-nums" />
          </FormField>
          <div className="grid gap-2">
            <FormField id="qa-payee" label="Who was paid" error={fields.vendor_name ?? fields.vendor_id}>
              <Input ref={payeeInput} {...fieldProps("qa-payee", fields.vendor_name ?? fields.vendor_id)} value={name} maxLength={120} autoComplete="off"
                onChange={(e) => typeName(e.target.value)} className="h-11 sm:h-9" />
            </FormField>
            {payees.length ? (
              <ul className="flex flex-wrap gap-2" aria-label={name ? "Matching payees" : "Paid lately"}>
                {payees.map((p) => (
                  <PayeeChip key={p.name} p={p} onPick={pick} />
                ))}
              </ul>
            ) : null}
          </div>
          <div className="grid grid-cols-2 gap-x-3 gap-y-4">
            <FormField id="qa-cat" label="Category" error={fields.category_id} className="col-span-2 sm:col-span-1">
              <PxSelect id="qa-cat" value={category} placeholder="Choose" invalid={Boolean(fields.category_id)} onChange={chooseCategory}
                items={list.categories.map((c) => ({ value: c.id, label: c.name }))} className="h-11 sm:h-9" />
            </FormField>
            <FormField id="qa-payer" label="Paid by" error={fields.paid_by_partner} className="col-span-2 sm:col-span-1">
              <PxSelect id="qa-payer" value={payer} onChange={(v) => { touched(); setPayer(v); }} className="h-11 sm:h-9"
                items={[...list.partners.map((p) => ({ value: p.id, label: p.me ? `${p.name} (you)` : p.name })), { value: COMPANY, label: "The company" }]} />
            </FormField>
            <FormField id="qa-day" label="Day" error={fields.expense_date}>
              <DateField id="qa-day" label="Day" value={day} max={todayIst()} onChange={(v) => { touched(); setDay(v); }} invalid={Boolean(fields.expense_date)} />
            </FormField>
            <FormField id="qa-mode" label="Paid with" error={fields.payment_mode}>
              <PxSelect id="qa-mode" value={payMode} onChange={(v) => { touched(); setPayMode(v); }} items={[...PAY_MODES]} className="h-11 sm:h-9" />
            </FormField>
          </div>
          {usual.length ? (
            <div className="grid gap-2">
              <p className="text-xs text-muted-foreground">Used most lately</p>
              <ul className="flex flex-wrap gap-2" aria-label="Categories used most lately">
                {usual.map((c) => (
                  <li key={c.id}>
                    <Button type="button" variant="outline" className="h-11 gap-2 px-3 sm:h-8" onClick={() => chooseCategory(c.id)}>
                      <Tag aria-hidden strokeWidth={1.5} />
                      {c.name}
                    </Button>
                  </li>
                ))}
              </ul>
            </div>
          ) : null}
        </fieldset>
      </form>
    </DetailSheet>
  );
}

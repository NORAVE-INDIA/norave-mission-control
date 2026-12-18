"use client";

import { Factory, History, Tag } from "lucide-react";
import Link from "next/link";
import { useRef, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { DateField, todayIst } from "@/components/shared/date-field";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { PriceInput } from "@/components/shared/price-input";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";

import { type BillReading, type Expense, type ExpenseInput, type ExpenseList, type WaitingBill, useSaveExpense } from "../api/expenses";
import { PAY_MODES } from "../lib/expense";
import { type Payee, guessCategory, lastCategoryOf, matchPayees, usualCategories } from "../lib/quick-add";
import type { QuickStart } from "./expense-sheet";
import { ScanBill } from "./scan-bill";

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
      <Button type="button" variant="outline" className="h-11 max-w-full gap-2 px-3 sm:h-8" onClick={() => onPick(p)}>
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
  /** Opens a saved expense: the one the same bill is already on. */
  onOpenOther: (id: string) => void;
};

/** What a scanned bill showed beyond the quick fields: its GST and bill details, sent with the expense. */
type BillDetails = { gstin: string; number: string; date: string; taxable: number; cgst: number; sgst: number; igst: number; cess: number };
const NO_DETAILS: BillDetails = { gstin: "", number: "", date: "", taxable: 0, cgst: 0, sgst: 0, igst: 0, cess: 0 };

/**
 * Quick add (Phase 9e1): an expense in two fields, the amount and who was paid, the way Splitwise and Spliit add one.
 * Everything else is filled and shown as small choices: today, paid by you (the company when you are not a partner),
 * the payee's last category or one guessed from the words, the way you paid last, split by the partners' shares.
 * More details opens the full form with all of it.
 */
export function QuickAddSheet({ list, onClose, onAdded, onMore, onOpenOther }: Props) {
  const me = list.partners.find((p) => p.me);
  const { can } = useSession();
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
  // Scan a bill (9e2): the bills added, what else the bill showed, and which fields came from it until changed.
  const [bills, setBills] = useState<WaitingBill[]>([]);
  const [details, setDetails] = useState<BillDetails>(NO_DETAILS);
  const [fromBill, setFromBill] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const mine = (field: string) => setFromBill((s) => (s.has(field) ? new Set([...s].filter((f) => f !== field)) : s));
  const save = useSaveExpense();
  const sending = useRef(false);
  const payeeInput = useRef<HTMLInputElement>(null);
  const err = save.error instanceof ApiError ? save.error : null;
  const fields: Record<string, string | undefined> = { ...(err?.fields ?? {}), ...local };
  const shown = ["total_paise", "vendor_name", "vendor_id", "category_id", "expense_date", "paid_by_partner", "payment_mode"];
  const general = err && (err.code === "PARTNERS_CHANGED" || !Object.keys(err.fields ?? {}).some((f) => shown.includes(f)));
  const payees = matchPayees(name, list);
  const usual = category ? [] : usualCategories(list);

  const hasGst = details.taxable > 0;
  // What was read from the bill but has no field here, said in words so a misread can be seen before saving.
  const billFacts = [
    hasGst ? `GST ${formatPaise(details.cgst + details.sgst + details.igst + details.cess)} (${details.igst > 0 ? "IGST" : "CGST and SGST"}) on ${formatPaise(details.taxable)}` : "",
    details.number ? `bill ${details.number}` : "",
    details.gstin ? `seller GSTIN ${details.gstin}` : "",
  ].filter(Boolean);
  const fromBillHint = (field: string) => (fromBill.has(field) ? "Read from the bill. Check it." : undefined);
  const readIn = (r: BillReading) => {
    touched();
    const filled = new Set<string>();
    if (r.total_paise > 0) {
      setTotal(r.total_paise);
      filled.add("total");
    }
    if (r.vendor_name) {
      const vendor = list.vendors.find((v) => (r.vendor_gstin && v.gstin === r.vendor_gstin) || v.name.toLowerCase() === r.vendor_name.toLowerCase());
      setName(vendor?.name ?? r.vendor_name);
      setVendorId(vendor?.id ?? "");
      setGstin(vendor?.gstin ?? "");
      filled.add("name");
    }
    const guess = r.category_id || lastCategoryOf(r.vendor_name, "", list) || guessCategory(r.vendor_name, list.categories);
    if (!categoryChosen && guess) {
      setCategory(guess);
      // Marked only when the bill named it; a guess from the name is not "read from the bill".
      if (r.category_id) filled.add("category");
    }
    if (r.bill_date) {
      setDay(r.bill_date);
      filled.add("day");
    }
    setDetails({ gstin: r.vendor_gstin, number: r.bill_number, date: r.bill_date, taxable: r.taxable_paise, cgst: r.cgst_paise, sgst: r.sgst_paise, igst: r.igst_paise, cess: r.cess_paise });
    setFromBill(filled);
  };

  const touched = () => {
    if (save.error) save.reset();
    if (Object.keys(local).length) setLocal({});
  };
  const chooseCategory = (id: string) => {
    touched();
    mine("category");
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
    total, vendor_name: name, vendor_id: vendorId, vendor_gstin: details.gstin || gstin, category_id: category, expense_date: day, payment_mode: payMode,
    paid_by: payer === COMPANY ? "company" : "partner", paid_by_partner: payer === COMPANY ? "" : payer, bills,
    hasGst: hasGst || Boolean(details.gstin || details.number), gstKind: details.igst > 0 ? "other" : "within", taxable: details.taxable || null,
    cgst: details.cgst || null, sgst: details.sgst || null, igst: details.igst || null, bill_number: details.number, bill_date: details.date,
  });

  const submit = (e?: React.FormEvent, confirm = false) => {
    e?.preventDefault();
    if (sending.current || busy) return;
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
      version: 0, partner_revision: list.revision, expense_date: day, bill_date: details.date, vendor_name: name.trim(), vendor_gstin: details.gstin,
      vendor_id: vendorId, bill_number: details.number, category_id: category, description: "", payment_mode: payMode,
      paid_by: payer === COMPANY ? "company" : "partner", paid_by_partner: payer === COMPANY ? "" : payer, taxable_paise: details.taxable,
      cgst_paise: details.cgst, sgst_paise: details.sgst, igst_paise: details.igst, cess_paise: details.cess, total_paise: total ?? 0,
      place_of_supply: "", reverse_charge: false, input_credit: "", split_mode: "shares", split: [], notes: "", confirm_duplicate: confirm,
      add_bills: bills.map((b) => b.id), remove_bills: [],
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
          <Button type="submit" form="quick-add" className="h-11 px-4 sm:h-9" disabled={save.isPending || busy}>
            {save.isPending ? "Saving" : "Add expense"}
          </Button>
          <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={save.isPending || busy} onClick={() => onMore(start())}>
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
          {err?.code === "DUPLICATE_BILL" ? (
            <div className="flex flex-wrap gap-2">
              <Button type="button" className="h-11 px-4 sm:h-9" onClick={() => submit(undefined, true)}>
                Save it again anyway
              </Button>
              {err.fields?.other_id ? (
                <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={() => onOpenOther(err.fields?.other_id ?? "")}>
                  Open the one saved
                </Button>
              ) : null}
            </div>
          ) : null}
          {list.scan_ready ? (
            <ScanBill
              disabled={save.isPending}
              onBill={(b) => setBills((all) => [...all, b])}
              onRead={readIn}
              onBusy={setBusy}
            />
          ) : can("integrations.manage") ? (
            // Only the owner can add the key, so only the owner is told where.
            <p className="text-xs text-muted-foreground">
              Scan a bill fills this from a photo once the free Groq key is saved in{" "}
              <Link href="/integrations" className="text-foreground underline underline-offset-4">
                Integrations
              </Link>
              .
            </p>
          ) : null}
          <FormField id="qa-amount" label="How much" error={fields.total_paise} hint={fromBillHint("total")}>
            <PriceInput id="qa-amount" autoFocus value={total} onChange={(v) => { touched(); mine("total"); setTotal(v); }}
              aria-invalid={fields.total_paise ? true : undefined} className="h-14 font-display text-2xl tabular-nums" />
          </FormField>
          <div className="grid gap-2">
            <FormField id="qa-payee" label="Who was paid" error={fields.vendor_name ?? fields.vendor_id} hint={fromBillHint("name")}>
              <Input ref={payeeInput} {...fieldProps("qa-payee", fields.vendor_name ?? fields.vendor_id)} value={name} maxLength={120} autoComplete="off"
                onChange={(e) => { mine("name"); typeName(e.target.value); }} className="h-11 sm:h-9" />
            </FormField>
            {payees.length ? (
              <ul className="flex flex-wrap gap-2" aria-label={name ? "Matching payees" : "Paid lately"}>
                {payees.map((p) => (
                  <PayeeChip key={p.name} p={p} onPick={pick} />
                ))}
              </ul>
            ) : null}
          </div>
          {bills.length || billFacts.length ? (
            <div className="grid gap-1 border-l-2 border-border pl-3 text-sm" aria-label="From the bill">
              {bills.map((b) => (
                <p key={b.id} className="flex flex-wrap items-center gap-x-3">
                  <span className="min-w-0 truncate">Bill added: {b.file_name}</span>
                  <Button type="button" variant="link" className="h-11 px-0 sm:h-8" onClick={() => setBills((all) => all.filter((x) => x.id !== b.id))}>
                    Take off
                  </Button>
                </p>
              ))}
              {billFacts.length ? <p className="break-words text-muted-foreground">Read from the bill: {billFacts.join(", ")}. More details to change it.</p> : null}
            </div>
          ) : null}
          <div className="grid grid-cols-2 gap-x-3 gap-y-4">
            <FormField id="qa-cat" label="Category" error={fields.category_id} hint={fromBillHint("category")} className="col-span-2 sm:col-span-1">
              <PxSelect id="qa-cat" value={category} placeholder="Choose" invalid={Boolean(fields.category_id)} onChange={chooseCategory}
                items={list.categories.map((c) => ({ value: c.id, label: c.name }))} className="h-11 sm:h-9" />
            </FormField>
            <FormField id="qa-payer" label="Paid by" error={fields.paid_by_partner} className="col-span-2 sm:col-span-1">
              <PxSelect id="qa-payer" value={payer} onChange={(v) => { touched(); setPayer(v); }} className="h-11 sm:h-9"
                items={[...list.partners.map((p) => ({ value: p.id, label: p.me ? `${p.name} (you)` : p.name })), { value: COMPANY, label: "The company" }]} />
            </FormField>
            <FormField id="qa-day" label="Day" error={fields.expense_date} hint={fromBillHint("day")}>
              <DateField id="qa-day" label="Day" value={day} max={todayIst()} onChange={(v) => { touched(); mine("day"); setDay(v); }} invalid={Boolean(fields.expense_date)} />
            </FormField>
            <FormField id="qa-mode" label="Paid with" error={fields.payment_mode} className="col-span-2">
              <ChoiceToggle label="Paid with" options={PAY_MODES} value={payMode} onChange={(v) => { touched(); setPayMode(v); }} describedBy={fields.payment_mode ? "qa-mode-error" : undefined} className="grid-cols-2 sm:grid-cols-3" />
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

"use client";

import { Building2, Circle, CircleSlash, Split, User } from "lucide-react";
import { useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { DateField, todayIst } from "@/components/shared/date-field";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { PriceInput } from "@/components/shared/price-input";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";

import type { ExpenseList } from "../api/expenses";
import { type Recurring, type RecurringInput, useSaveRecurring } from "../api/recurring";
import { PAY_MODES } from "../lib/expense";

const PAID_BY = [
  { value: "company", label: "The company", icon: Building2 },
  { value: "partner", label: "A partner", icon: User },
] as const;
const GST_KINDS = [
  { value: "none", label: "No GST", icon: CircleSlash },
  { value: "within", label: "CGST and SGST", icon: Split },
  { value: "other", label: "IGST", icon: Circle },
] as const;
const DAYS = Array.from({ length: 31 }, (_, i) => ({ value: String(i + 1), label: i >= 28 ? `${i + 1} (the last day in a shorter month)` : String(i + 1) }));
const KNOWN = new Set(["vendor_name", "vendor_gstin", "vendor_id", "category_id", "description", "payment_mode", "paid_by", "paid_by_partner", "total_paise", "taxable_paise", "cgst_paise", "sgst_paise", "igst_paise", "day_of_month", "starts_on", "ends_on"]);

type Draft = Omit<RecurringInput, "total_paise" | "taxable_paise" | "cgst_paise" | "sgst_paise" | "igst_paise"> & {
  total: number | null;
  gst: "none" | "within" | "other";
  taxable: number | null;
  cgst: number | null;
  sgst: number | null;
  igst: number | null;
};

function draftOf(x: Recurring | null, me: string, money: boolean): Draft {
  if (!x) {
    const today = todayIst();
    return { version: 0, vendor_name: "", vendor_gstin: "", vendor_id: "", category_id: "", description: "", payment_mode: "upi",
      paid_by: money ? "company" : "partner", paid_by_partner: money ? "" : me, cess_paise: 0, day_of_month: Number(today.slice(8)),
      starts_on: today, ends_on: "", total: null, gst: "none", taxable: null, cgst: null, sgst: null, igst: null };
  }
  return { version: x.version, vendor_name: x.vendor_name, vendor_gstin: x.vendor_gstin, vendor_id: x.vendor_id, category_id: x.category_id,
    description: x.description, payment_mode: x.payment_mode, paid_by: x.paid_by, paid_by_partner: x.paid_by_partner, cess_paise: x.cess_paise,
    day_of_month: x.day_of_month, starts_on: x.starts_on, ends_on: x.ends_on, total: x.total_paise,
    gst: x.igst_paise > 0 ? "other" : x.taxable_paise > 0 || x.cgst_paise > 0 ? "within" : "none",
    taxable: x.taxable_paise || null, cgst: x.cgst_paise || null, sgst: x.sgst_paise || null, igst: x.igst_paise || null };
}

type Props = {
  cost: Recurring | null;
  list: ExpenseList;
  /** Owners, admins and finance: every recurring cost. Anyone else is a partner adding only the ones they pay. */
  money: boolean;
  onClose: () => void;
  onSaved: (message: string) => void;
};

/** Add or change a recurring cost (11c). A change applies to the months to come, never to an expense already added. */
export function RecurringSheet({ cost, list, money, onClose, onSaved }: Props) {
  const me = list.partners.find((p) => p.me)?.id ?? "";
  const [draft, setDraft] = useState<Draft>(() => draftOf(cost, me, money));
  const save = useSaveRecurring();
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setDraft((d) => ({ ...d, [k]: v }));
  const fields = save.error instanceof ApiError ? (save.error.fields ?? {}) : {};
  const general = save.error && !Object.keys(fields).some((f) => KNOWN.has(f)) ? errorMessage(save.error) : "";
  const partners = list.partners.filter((p) => money || p.id === me);

  const submit = () => {
    const within = draft.gst === "within";
    const body: RecurringInput = {
      version: draft.version,
      vendor_name: draft.vendor_name,
      vendor_gstin: draft.gst === "none" ? "" : draft.vendor_gstin.trim().toUpperCase(),
      vendor_id: draft.vendor_id,
      category_id: draft.category_id,
      description: draft.description,
      payment_mode: draft.payment_mode,
      paid_by: draft.paid_by,
      paid_by_partner: draft.paid_by === "partner" ? draft.paid_by_partner : "",
      cess_paise: draft.cess_paise,
      day_of_month: draft.day_of_month,
      starts_on: draft.starts_on,
      ends_on: draft.ends_on,
      total_paise: draft.total ?? 0,
      taxable_paise: draft.gst === "none" ? 0 : (draft.taxable ?? 0),
      cgst_paise: within ? (draft.cgst ?? 0) : 0,
      sgst_paise: within ? (draft.sgst ?? 0) : 0,
      igst_paise: draft.gst === "other" ? (draft.igst ?? 0) : 0,
    };
    save.mutate(
      { id: cost?.id ?? null, body },
      {
        onSuccess: () => {
          onSaved(cost ? `${draft.vendor_name} saved. The change applies from the next month it is added.` : `${draft.vendor_name} added. It goes into Expenses by itself on its day.`);
          onClose();
        },
      },
    );
  };

  return (
    <DetailSheet
      open
      onOpenChange={(o) => !o && !save.isPending && onClose()}
      title={cost ? cost.vendor_name : "New recurring cost"}
      description="Added to Expenses by itself on its day each month, once, and split between the partners."
      footer={
        <div className="grid gap-2">
          {general ? (
            <p role="alert" className="text-sm text-danger">
              {general}
            </p>
          ) : null}
          <Button type="button" className="h-11 w-fit px-4 sm:h-9" disabled={save.isPending} onClick={submit}>
            {save.isPending ? "Saving" : cost ? "Save recurring cost" : "Add recurring cost"}
          </Button>
        </div>
      }
    >
      <fieldset disabled={save.isPending} className="grid gap-5 p-4 sm:p-5">
        {list.vendors.length > 0 ? (
          <FormField id="rec-vendor-pick" label="Vendor" error={fields.vendor_id} hint="Fills the name and GSTIN.">
            <PxSelect
              id="rec-vendor-pick"
              value={draft.vendor_id}
              onChange={(v) => {
                const picked = list.vendors.find((x) => x.id === v);
                setDraft((d) => (picked ? { ...d, vendor_id: v, vendor_name: picked.name, vendor_gstin: picked.gstin || d.vendor_gstin } : { ...d, vendor_id: v }));
              }}
              invalid={Boolean(fields.vendor_id)}
              items={[{ value: "", label: "None, type the name" }, ...list.vendors.map((v) => ({ value: v.id, label: v.name, description: v.gstin || undefined }))]}
              className="h-11 sm:h-9"
            />
          </FormField>
        ) : null}
        <FormField id="rec-vendor" label="Who is paid" error={fields.vendor_name}>
          <Input {...fieldProps("rec-vendor", fields.vendor_name)} value={draft.vendor_name} maxLength={120} autoComplete="off" onChange={(e) => setDraft((d) => ({ ...d, vendor_name: e.target.value, vendor_id: "" }))} />
        </FormField>
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id="rec-category" label="Category" error={fields.category_id}>
            <PxSelect id="rec-category" value={draft.category_id} onChange={(v) => set("category_id", v)} invalid={Boolean(fields.category_id)} placeholder="Choose a category" items={list.categories.map((c) => ({ value: c.id, label: c.name }))} className="h-11 sm:h-9" />
          </FormField>
          <FormField id="rec-total" label="Amount each month" error={fields.total_paise}>
            <PriceInput {...fieldProps("rec-total", fields.total_paise)} value={draft.total} onChange={(v) => set("total", v)} />
          </FormField>
        </div>
        <FormField id="rec-desc" label="What for (optional)" error={fields.description}>
          <Input {...fieldProps("rec-desc", fields.description)} value={draft.description} maxLength={300} autoComplete="off" onChange={(e) => set("description", e.target.value)} />
        </FormField>
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id="rec-day" label="Day of the month" error={fields.day_of_month}>
            <PxSelect id="rec-day" value={String(draft.day_of_month)} onChange={(v) => set("day_of_month", Number(v))} invalid={Boolean(fields.day_of_month)} items={DAYS} className="h-11 sm:h-9" />
          </FormField>
          <FormField id="rec-mode" label="How it is paid" error={fields.payment_mode} className="sm:col-span-2">
            <ChoiceToggle label="How it is paid" options={PAY_MODES} value={draft.payment_mode} onChange={(v) => set("payment_mode", v)} describedBy={fields.payment_mode ? "rec-mode-error" : undefined} className="grid-cols-2 sm:grid-cols-3" />
          </FormField>
        </div>
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id="rec-from" label="From" error={fields.starts_on} hint="A day gone by starts from the next due day.">
            <DateField id="rec-from" label="From" value={draft.starts_on} onChange={(v) => set("starts_on", v)} invalid={Boolean(fields.starts_on)} />
          </FormField>
          <FormField id="rec-until" label="Until (optional)" error={fields.ends_on} hint="Leave it empty to keep it going.">
            <DateField id="rec-until" label="Until" value={draft.ends_on} onChange={(v) => set("ends_on", v)} min={draft.starts_on || undefined} clearable invalid={Boolean(fields.ends_on)} />
          </FormField>
        </div>
        <div className="grid gap-2">
          {money ? (
            <ChoiceToggle label="Who pays" options={PAID_BY} value={draft.paid_by} onChange={(v) => setDraft((d) => ({ ...d, paid_by: v, paid_by_partner: v === "partner" ? d.paid_by_partner || me : "" }))} />
          ) : (
            <p className="text-sm text-muted-foreground">You pay this one. Owners, admins and finance add the company&apos;s recurring costs.</p>
          )}
          {draft.paid_by === "partner" ? (
            <FormField id="rec-partner" label="The partner who pays" error={fields.paid_by_partner}>
              <PxSelect id="rec-partner" value={draft.paid_by_partner} onChange={(v) => set("paid_by_partner", v)} invalid={Boolean(fields.paid_by_partner)} disabled={!money} placeholder="Choose a partner" items={partners.map((p) => ({ value: p.id, label: p.me ? `${p.name} (you)` : p.name }))} className="h-11 sm:h-9" />
            </FormField>
          ) : null}
        </div>
        <div className="grid gap-3 border-t border-border pt-4">
          <ChoiceToggle label="GST on the bill" options={GST_KINDS} value={draft.gst} onChange={(v) => set("gst", v)} className="grid-cols-3" itemClassName="px-3" />
          {draft.gst !== "none" ? (
            <div className="grid gap-4 sm:grid-cols-2">
              <FormField id="rec-gstin" label="Vendor's GSTIN" error={fields.vendor_gstin}>
                <Input {...fieldProps("rec-gstin", fields.vendor_gstin)} value={draft.vendor_gstin} maxLength={15} autoComplete="off" className="uppercase" onChange={(e) => set("vendor_gstin", e.target.value)} />
              </FormField>
              <FormField id="rec-taxable" label="Taxable value" error={fields.taxable_paise}>
                <PriceInput {...fieldProps("rec-taxable", fields.taxable_paise)} value={draft.taxable} onChange={(v) => set("taxable", v)} />
              </FormField>
              {draft.gst === "within" ? (
                <>
                  <FormField id="rec-cgst" label="CGST" error={fields.cgst_paise}>
                    <PriceInput {...fieldProps("rec-cgst", fields.cgst_paise)} value={draft.cgst} onChange={(v) => set("cgst", v)} />
                  </FormField>
                  <FormField id="rec-sgst" label="SGST" error={fields.sgst_paise}>
                    <PriceInput {...fieldProps("rec-sgst", fields.sgst_paise)} value={draft.sgst} onChange={(v) => set("sgst", v)} />
                  </FormField>
                </>
              ) : (
                <FormField id="rec-igst" label="IGST" error={fields.igst_paise}>
                  <PriceInput {...fieldProps("rec-igst", fields.igst_paise)} value={draft.igst} onChange={(v) => set("igst", v)} />
                </FormField>
              )}
            </div>
          ) : null}
        </div>
      </fieldset>
    </DetailSheet>
  );
}

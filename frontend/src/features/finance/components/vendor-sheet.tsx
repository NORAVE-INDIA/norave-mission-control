"use client";

import Link from "next/link";
import { useRef, useState } from "react";

import { dayLabel } from "@/components/shared/date-field";
import { DetailSheet } from "@/components/shared/detail-sheet";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";

import { type Vendor, type VendorInput, useSaveVendor } from "../api/vendors";
import { LicencesPart } from "./vendor-licences";

type Draft = Omit<VendorInput, "version">;

function draftOf(v: Vendor | null): Draft {
  return v
    ? { name: v.name, gstin: v.gstin, makes: v.makes, phone: v.phone, email: v.email, notes: v.notes, active: v.active }
    : { name: "", gstin: "", makes: "", phone: "", email: "", notes: "", active: true };
}

/** What was spent with a vendor, with the latest expenses, for people who see expenses. */
function SpendPart({ spend }: { spend: NonNullable<Vendor["spend"]> }) {
  return (
    <section aria-labelledby="vendor-spend" className="grid gap-2 border-t border-border pt-4">
      <h3 id="vendor-spend" className="text-xs tracking-[0.2em] text-muted-foreground uppercase">
        Spent with them
      </h3>
      {spend.expenses === 0 ? (
        <p className="text-sm text-muted-foreground">No expense names this vendor yet. Pick it on an expense and it shows here.</p>
      ) : (
        <>
          <p className="text-sm">
            <span className="font-display text-lg tabular-nums">{formatPaise(spend.total_paise)}</span>
            <span className="text-muted-foreground"> over {spend.expenses === 1 ? "1 expense" : `${spend.expenses} expenses`}</span>
          </p>
          <ul className="grid" aria-label="Latest expenses">
            {spend.recent.map((x) => (
              <li key={x.id} className="border-b border-border last:border-b-0">
                <Link href={`/expenses?expense=${encodeURIComponent(x.id)}`} className="flex min-h-11 items-center justify-between gap-3 py-2 text-sm hover:underline">
                  <span className="min-w-0 truncate">
                    {dayLabel(x.expense_date)}, {x.description || x.category_name}
                  </span>
                  <span className="tabular-nums">{formatPaise(x.total_paise)}</span>
                </Link>
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  );
}

const PO_WORDS: Record<string, string> = { draft: "Draft", ordered: "Ordered", received: "Received", closed_short: "Closed short", cancelled: "Cancelled" };

/** The vendor's purchase orders (Phase 12a), newest first, for people who see purchase orders. */
function OrdersPart({ orders }: { orders: NonNullable<Vendor["purchase_orders"]> }) {
  return (
    <section aria-labelledby="vendor-orders" className="grid gap-2 border-t border-border pt-4">
      <h3 id="vendor-orders" className="text-xs tracking-[0.2em] text-muted-foreground uppercase">
        Purchase orders
      </h3>
      {orders.length === 0 ? (
        <p className="text-sm text-muted-foreground">No purchase order to this vendor yet.</p>
      ) : (
        <ul className="grid" aria-label="Purchase orders to this vendor">
          {orders.map((o) => (
            <li key={o.id} className="border-b border-border last:border-b-0">
              <Link href={`/purchase-orders?po=${encodeURIComponent(o.id)}`} className="flex min-h-11 items-center justify-between gap-3 py-2 text-sm hover:underline">
                <span className="min-w-0 truncate tabular-nums">
                  {o.number}, {o.pieces} pieces{o.expected_on ? `, ready by ${dayLabel(o.expected_on)}` : ""}
                </span>
                <span className="shrink-0 text-muted-foreground">{PO_WORDS[o.state] ?? o.state}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

/**
 * One vendor (Phase 11a), added or changed by owners, admins and finance. Others who see vendors (operations, partners)
 * read it and are told who changes it. A name or GSTIN already on another vendor offers to open that one.
 */
export function VendorSheet({ vendor, open, onOpenChange, onOpenOther }: { vendor: Vendor | null; open: boolean; onOpenChange: (open: boolean) => void; onOpenOther: (id: string) => void }) {
  const { can } = useSession();
  const [draft, setDraft] = useState<Draft>(() => draftOf(vendor));
  // The version first read: a background refresh never lets a save go over someone else's change.
  const [baseVersion] = useState(vendor?.version ?? 0);
  const save = useSaveVendor();
  const sending = useRef(false);
  const editable = vendor ? vendor.can_change : can("vendors.manage");
  const err = save.error instanceof ApiError ? save.error : null;
  const fields = err?.fields ?? {};
  const shown = ["name", "gstin", "makes", "phone", "email", "notes"];
  const general = err && (err.code === "STALE_VERSION" || !Object.keys(fields).some((f) => shown.includes(f)));
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => {
    if (save.error) save.reset();
    setDraft((d) => ({ ...d, [k]: v }));
  };
  const submit = () => {
    if (sending.current) return;
    sending.current = true;
    save.mutate(
      { id: vendor?.id, version: baseVersion, ...draft, gstin: draft.gstin.trim().toUpperCase() },
      {
        onSuccess: () => onOpenChange(false),
        onError: () => {
          sending.current = false;
        },
      },
    );
  };

  return (
    <DetailSheet
      open={open}
      onOpenChange={(o) => !save.isPending && onOpenChange(o)}
      title={vendor ? vendor.name : "New vendor"}
      description={vendor ? [vendor.makes, vendor.active ? "" : "Switched off"].filter(Boolean).join(", ") || "Vendor" : "Someone NORAVÉ buys from or pays."}
      footer={
        editable ? (
          <Button type="button" className="h-11 px-4 sm:h-9" disabled={save.isPending} onClick={submit}>
            {save.isPending ? "Saving" : vendor ? "Save vendor" : "Add vendor"}
          </Button>
        ) : (
          <p className="text-sm text-muted-foreground">Only owners, admins and finance add or change vendors.</p>
        )
      }
    >
      <fieldset disabled={!editable || save.isPending} className="grid gap-5 p-4 sm:p-5">
        {general ? (
          <p role="alert" className="text-sm text-danger">
            {errorMessage(err)}
          </p>
        ) : null}
        {fields.other_id ? (
          <Button type="button" variant="outline" className="h-11 w-fit sm:h-9" onClick={() => onOpenOther(fields.other_id)}>
            Open that vendor
          </Button>
        ) : null}
        <FormField id="vendor-name" label="Name" error={fields.name}>
          <Input {...fieldProps("vendor-name", fields.name)} value={draft.name} maxLength={120} autoComplete="off" onChange={(e) => set("name", e.target.value)} className="h-11 sm:h-9" />
        </FormField>
        <FormField id="vendor-makes" label="What they make or do" error={fields.makes} hint="A few words, like belts and wallets, or web hosting.">
          <Input {...fieldProps("vendor-makes", fields.makes, true)} value={draft.makes} maxLength={200} onChange={(e) => set("makes", e.target.value)} className="h-11 sm:h-9" />
        </FormField>
        <FormField id="vendor-gstin" label="GSTIN" error={fields.gstin} hint="Leave it empty if they have none.">
          <Input {...fieldProps("vendor-gstin", fields.gstin, true)} value={draft.gstin} maxLength={15} autoComplete="off" spellCheck={false}
            onChange={(e) => set("gstin", e.target.value.toUpperCase())} className="h-11 font-mono tracking-wide sm:h-9" />
        </FormField>
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id="vendor-phone" label="Phone" error={fields.phone}>
            <Input {...fieldProps("vendor-phone", fields.phone)} type="tel" value={draft.phone} maxLength={40} autoComplete="off" onChange={(e) => set("phone", e.target.value)} className="h-11 sm:h-9" />
          </FormField>
          <FormField id="vendor-email" label="Email" error={fields.email}>
            <Input {...fieldProps("vendor-email", fields.email)} type="email" value={draft.email} maxLength={200} autoComplete="off" onChange={(e) => set("email", e.target.value)} className="h-11 sm:h-9" />
          </FormField>
        </div>
        <FormField id="vendor-notes" label="Notes" error={fields.notes} hint="Minimum order, how they like to be paid, who to ask for.">
          <Textarea {...fieldProps("vendor-notes", fields.notes, true)} value={draft.notes} maxLength={500} rows={3} onChange={(e) => set("notes", e.target.value)} />
        </FormField>
        {vendor ? (
          <label className="flex min-h-11 items-center justify-between gap-3 text-sm">
            <span className="grid">
              Active
              <span className="text-xs text-muted-foreground">Switched off, it is no longer offered on new expenses. Old ones keep it.</span>
            </span>
            {/* The switch does not follow the fieldset, so it is locked here too. */}
            <Switch checked={draft.active} disabled={!editable || save.isPending} onCheckedChange={(v) => set("active", v)} aria-label="Active" />
          </label>
        ) : null}
        {vendor?.lead_id ? (
          <p className="text-sm text-muted-foreground">
            Made from the lead{" "}
            {can("leads.view") ? (
              <Link href={`/leads?q=${encodeURIComponent(vendor.lead_name)}`} className="text-foreground underline underline-offset-4">
                {vendor.lead_name}
              </Link>
            ) : (
              vendor.lead_name
            )}
            .
          </p>
        ) : null}
        {vendor?.spend ? <SpendPart spend={vendor.spend} /> : null}
        {vendor?.purchase_orders ? <OrdersPart orders={vendor.purchase_orders} /> : null}
        {vendor?.licences ? <LicencesPart vendor={vendor} /> : null}
        {vendor ? (
          <p className="text-xs text-muted-foreground">
            Added by {vendor.created_by_name}
            {vendor.updated_at !== vendor.created_at ? `, last changed by ${vendor.updated_by_name}` : ""}.
          </p>
        ) : null}
      </fieldset>
    </DetailSheet>
  );
}

"use client";

import { useId } from "react";
import { MapPin, UserRound } from "lucide-react";

import { PxSelect } from "@/components/shared/px-select";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { cn } from "@/lib/utils";

import type { InvoiceInput } from "../api/invoices";
import { Field, Section } from "@/components/shared/form-bits";

type Props = {
  v: InvoiceInput;
  set: (k: keyof InvoiceInput) => (value: string) => void;
  setShipSame: (same: boolean) => void;
  errors: Record<string, string>;
  states: { code: string; name: string }[];
  /** The seller's state, to say whether the sale is inside it or not. "" when not known. */
  homeState: string;
  disabled: boolean;
};

function StatePick({ id, label, value, onChange, error, states, disabled }: { id: string; label: string; value: string; onChange: (v: string) => void; error?: string; states: Props["states"]; disabled: boolean }) {
  return (
    <div className="grid min-w-0 content-start gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      <PxSelect
        id={id}
        value={value}
        onChange={onChange}
        items={states.map((s) => ({ value: s.code, label: s.name, description: `GST code ${s.code}` }))}
        placeholder="Choose the state"
        disabled={disabled}
        invalid={!!error}
        describedBy={`${id}-note`}
        className="h-11 w-full sm:h-9"
        contentClassName="max-h-80"
      />
      <p id={`${id}-note`} className={cn("text-xs", error ? "text-danger" : "text-muted-foreground")}>
        {error || "\u00a0"}
      </p>
    </div>
  );
}

/** Who buys and where the goods go. The state the goods go to decides CGST and SGST or IGST. */
export function InvoiceBuyer({ v, set, setShipSame, errors, states, homeState, disabled }: Props) {
  const id = useId();
  const place = v.ship_same ? v.bill_state : v.ship_state;
  const placeName = states.find((s) => s.code === place)?.name;
  const supply = !placeName
    ? "Choose the state and the tax follows from it."
    : homeState && place === homeState
      ? `Place of supply ${placeName} (${place}). Same state as the seller, so CGST and SGST.`
      : `Place of supply ${placeName} (${place}). Another state, so IGST.`;
  return (
    <>
      <Section title="Buyer" icon={UserRound} text="A business buyer adds its GSTIN so it can claim the tax back.">
        <div className="grid gap-x-4 gap-y-1 md:grid-cols-2">
          <Field id={`${id}-name`} label="Name" value={v.buyer_name} onChange={set("buyer_name")} error={errors.buyer_name} max={120} disabled={disabled} autoComplete="off" />
          <Field id={`${id}-gstin`} label="GSTIN" value={v.buyer_gstin} onChange={set("buyer_gstin")} error={errors.buyer_gstin} hint="Only for a business buyer" max={15} upper disabled={disabled} autoComplete="off" />
          <Field id={`${id}-phone`} label="Mobile number" value={v.buyer_phone} onChange={set("buyer_phone")} error={errors.buyer_phone} max={16} inputMode="tel" disabled={disabled} autoComplete="off" />
          <Field id={`${id}-email`} label="Email" value={v.buyer_email} onChange={set("buyer_email")} error={errors.buyer_email} max={254} inputMode="email" disabled={disabled} autoComplete="off" />
        </div>
      </Section>

      <Section title="Addresses" icon={MapPin} text={supply}>
        <div className="grid gap-x-4 gap-y-1 md:grid-cols-2">
          <Field id={`${id}-b1`} label="Billing address" value={v.bill_line1} onChange={set("bill_line1")} error={errors.bill_line1} max={120} disabled={disabled} className="md:col-span-2" autoComplete="off" />
          <Field id={`${id}-b2`} label="Address line 2" value={v.bill_line2} onChange={set("bill_line2")} error={errors.bill_line2} hint="Optional" max={120} disabled={disabled} className="md:col-span-2" autoComplete="off" />
          <Field id={`${id}-bc`} label="City" value={v.bill_city} onChange={set("bill_city")} error={errors.bill_city} max={60} disabled={disabled} autoComplete="off" />
          <Field id={`${id}-bp`} label="PIN code" value={v.bill_pincode} onChange={set("bill_pincode")} error={errors.bill_pincode} max={6} inputMode="numeric" disabled={disabled} autoComplete="off" />
          <StatePick id={`${id}-bs`} label="State" value={v.bill_state} onChange={set("bill_state")} error={errors.bill_state} states={states} disabled={disabled} />
        </div>
        <label htmlFor={`${id}-same`} className="flex min-h-11 cursor-pointer items-center gap-3 text-sm text-foreground">
          <Checkbox id={`${id}-same`} checked={v.ship_same} onCheckedChange={(c) => setShipSame(c === true)} disabled={disabled} />
          Deliver to the billing address
        </label>
        {!v.ship_same ? (
          <div className="grid gap-x-4 gap-y-1 border-t border-border pt-4 md:grid-cols-2">
            <Field id={`${id}-sn`} label="Deliver to" value={v.ship_name} onChange={set("ship_name")} error={errors.ship_name} hint="The buyer's name when empty" max={120} disabled={disabled} className="md:col-span-2" autoComplete="off" />
            <Field id={`${id}-s1`} label="Delivery address" value={v.ship_line1} onChange={set("ship_line1")} error={errors.ship_line1} max={120} disabled={disabled} className="md:col-span-2" autoComplete="off" />
            <Field id={`${id}-s2`} label="Address line 2" value={v.ship_line2} onChange={set("ship_line2")} error={errors.ship_line2} hint="Optional" max={120} disabled={disabled} className="md:col-span-2" autoComplete="off" />
            <Field id={`${id}-sc`} label="City" value={v.ship_city} onChange={set("ship_city")} error={errors.ship_city} max={60} disabled={disabled} autoComplete="off" />
            <Field id={`${id}-sp`} label="PIN code" value={v.ship_pincode} onChange={set("ship_pincode")} error={errors.ship_pincode} max={6} inputMode="numeric" disabled={disabled} autoComplete="off" />
            <StatePick id={`${id}-ss`} label="State" value={v.ship_state} onChange={set("ship_state")} error={errors.ship_state} states={states} disabled={disabled} />
          </div>
        ) : null}
      </Section>
    </>
  );
}

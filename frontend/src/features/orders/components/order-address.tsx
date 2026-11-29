"use client";

import { useId, useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { PxSelect } from "@/components/shared/px-select";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError } from "@/lib/api/client";

import { useOrderStep } from "../api/hooks";
import type { Address, OrderDetail } from "../api/schemas";
import { type Done, type Errors, errorsOf, FieldNote } from "./order-parts";

/** Change the delivery address before packing (13b-2b). The checks are checkout's, and the shopper is emailed. */

type AddressBody = Omit<Address, "state" | "gstin"> & { reason: string; version: number };
type TextField = Exclude<keyof AddressBody, "version">;

type FieldProps = {
  field: TextField;
  label: string;
  hint?: string;
  max: number;
  body: AddressBody;
  errors: Errors;
  disabled: boolean;
  onChange: (field: TextField, value: string) => void;
  inputMode?: "numeric" | "tel";
};

function Field({ field, label, hint, max, body, errors, disabled, onChange, inputMode }: FieldProps) {
  const id = useId();
  return (
    <div className="grid content-start gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      <Input id={id} value={body[field]} maxLength={max} inputMode={inputMode} disabled={disabled} aria-invalid={!!errors[field]} aria-describedby={`${id}-n`} onChange={(e) => onChange(field, e.target.value)} className="h-11 sm:h-9" />
      <FieldNote id={`${id}-n`} error={errors[field]} hint={hint} />
    </div>
  );
}

function AddressForm({ order, address, onClose, onDone }: { order: OrderDetail; address: Address; onClose: () => void; onDone: Done }) {
  const id = useId();
  const [body, setBody] = useState<AddressBody>(() => ({
    name: address.name,
    phone: address.phone,
    line1: address.line1,
    line2: address.line2,
    landmark: address.landmark,
    city: address.city,
    state_code: address.state_code,
    pincode: address.pincode,
    note: address.note,
    reason: "",
    version: order.version,
  }));
  const [errors, setErrors] = useState<Errors>({});
  const change = useOrderStep<AddressBody>("address");
  const set = (field: TextField, value: string) => setBody((b) => ({ ...b, [field]: value }));
  const busy = change.isPending;
  const submit = () => {
    setErrors({});
    change.mutate(
      { id: order.id, body },
      {
        onSuccess: () => {
          onClose();
          onDone("Address changed. The shopper is emailed the new one.");
        },
        onError: (err) =>
          // The form keeps the address as it was when opened, so a change by someone else meanwhile needs a fresh start.
          setErrors(err instanceof ApiError && err.code === "STALE_VERSION" ? { form: "Someone changed this order while the form was open. Close it and open it again to see the order as it is now." } : errorsOf(err)),
      },
    );
  };
  const props = { body, errors, disabled: busy, onChange: set };
  const states = order.states.map((s) => ({ value: s.code, label: s.name }));
  return (
    <FormModal open onOpenChange={(v) => !v && onClose()} title="Change the address" description={order.hold ? "Only before packing. The shopper is emailed the new address. The order stays on hold until someone releases it." : "Only before packing. The shopper is emailed the new address."} submitLabel="Save" pending={busy} error={errors.form} onSubmit={submit}>
      <div className="grid gap-3 sm:grid-cols-2">
        <Field field="name" label="Name for delivery" max={80} {...props} />
        <Field field="phone" label="Mobile number" max={16} inputMode="tel" {...props} />
      </div>
      <Field field="line1" label="House and street" max={120} {...props} />
      <div className="grid gap-3 sm:grid-cols-2">
        <Field field="line2" label="Area" hint="Optional." max={120} {...props} />
        <Field field="landmark" label="Landmark" hint="Optional." max={80} {...props} />
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <Field field="pincode" label="Pincode" max={6} inputMode="numeric" {...props} />
        <Field field="city" label="City" max={60} {...props} />
        <div className="grid content-start gap-1.5">
          <Label htmlFor={`${id}-s`}>State</Label>
          <PxSelect id={`${id}-s`} label="State" value={body.state_code} items={states} placeholder="Choose the state" onChange={(v) => set("state_code", v)} disabled={busy} invalid={!!errors.state_code} describedBy={`${id}-sn`} className="h-11 sm:h-9" />
          <FieldNote id={`${id}-sn`} error={errors.state_code} />
        </div>
      </div>
      <Field field="note" label="Note for delivery" hint="Optional. For the courier." max={200} {...props} />
      <Field field="reason" label="Why" hint="For example: the shopper asked on WhatsApp." max={300} {...props} />
    </FormModal>
  );
}

/** Under the address: Change the address while the order is still to pack, for the people who pack. */
export function AddressChange({ order, onDone }: { order: OrderDetail; onDone: Done }) {
  const { can } = useSession();
  const [open, setOpen] = useState(false);
  if (order.status !== "paid" || !order.address || order.states.length === 0) return null;
  if (!can("orders.fulfil")) return <p className="mt-3 text-sm text-muted-foreground">Only owners, admins and operations change the address.</p>;
  return (
    <>
      <Button type="button" variant="outline" className="mt-3 h-11 px-4 sm:h-9" onClick={() => setOpen(true)}>
        Change the address
      </Button>
      {open ? <AddressForm order={order} address={order.address} onClose={() => setOpen(false)} onDone={onDone} /> : null}
    </>
  );
}

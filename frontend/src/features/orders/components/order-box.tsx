"use client";

import { useId, useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { formatStamp } from "@/lib/format";

import { type BoxBody, useSetBox } from "../api/hooks";
import type { OrderDetail } from "../api/schemas";
import { type Done, type Errors, errorsOf, FieldNote } from "./order-parts";

/** Proof for a claim (13b-3b): the box an order goes out in. Couriers and Shiprocket settle weight and damage claims
 * on its weight and size, so they are asked at packing and can be corrected later by the people who pack. */

/** The four boxes as typed; anything that is not a whole number goes as 0, which the server refuses on its field. */
export type BoxDraft = { weight_g: string; length_cm: string; width_cm: string; height_cm: string };

export const EMPTY_BOX: BoxDraft = { weight_g: "", length_cm: "", width_cm: "", height_cm: "" };

export function boxBody(d: BoxDraft): BoxBody {
  const n = (s: string) => (/^\d{1,5}$/.test(s.trim()) ? Number(s.trim()) : 0);
  return { weight_g: n(d.weight_g), length_cm: n(d.length_cm), width_cm: n(d.width_cm), height_cm: n(d.height_cm) };
}

/** The box in one line: 450 g, 30 × 20 × 10 cm. */
export function boxText(b: BoxBody): string {
  return `${b.weight_g} g, ${b.length_cm} × ${b.width_cm} × ${b.height_cm} cm`;
}

const SIDES = [
  ["length_cm", "Length"],
  ["width_cm", "Width"],
  ["height_cm", "Height"],
] as const;

/** Weight and size of the packed box, with each field's message from the server (fields named box.weight_g and so on). */
export function BoxFields({ value, onChange, errors, disabled }: { value: BoxDraft; onChange: (v: BoxDraft) => void; errors: Errors; disabled: boolean }) {
  const id = useId();
  const set = (key: keyof BoxDraft) => (e: React.ChangeEvent<HTMLInputElement>) => onChange({ ...value, [key]: e.target.value });
  return (
    <fieldset className="m-0 grid gap-3 border-0 p-0">
      <legend className="mb-2 text-sm text-foreground">The packed box</legend>
      <div className="grid gap-1.5 sm:max-w-48">
        <Label htmlFor={`${id}-w`}>Weight, in grams</Label>
        <Input id={`${id}-w`} value={value.weight_g} inputMode="numeric" maxLength={5} disabled={disabled} aria-invalid={!!errors["box.weight_g"]} aria-describedby={`${id}-wn`} onChange={set("weight_g")} className="h-11 sm:h-9" />
        <FieldNote id={`${id}-wn`} error={errors["box.weight_g"]} hint="Weigh it closed, label on." />
      </div>
      <div className="grid grid-cols-3 gap-3 sm:max-w-md">
        {SIDES.map(([key, label]) => (
          <div key={key} className="grid gap-1.5">
            <Label htmlFor={`${id}-${key}`}>{label}, cm</Label>
            <Input id={`${id}-${key}`} value={value[key]} inputMode="numeric" maxLength={3} disabled={disabled} aria-invalid={!!errors[`box.${key}`]} aria-describedby={`${id}-${key}n`} onChange={set(key)} className="h-11 sm:h-9" />
            <FieldNote id={`${id}-${key}n`} error={errors[`box.${key}`]} />
          </div>
        ))}
      </div>
    </fieldset>
  );
}

function ChangeBox({ order, onClose, onDone }: { order: OrderDetail; onClose: () => void; onDone: Done }) {
  const b = order.box;
  const [draft, setDraft] = useState<BoxDraft>(
    b ? { weight_g: String(b.weight_g), length_cm: String(b.length_cm), width_cm: String(b.width_cm), height_cm: String(b.height_cm) } : EMPTY_BOX,
  );
  const [errors, setErrors] = useState<Errors>({});
  const save = useSetBox();
  const submit = () => {
    setErrors({});
    save.mutate(
      { id: order.id, body: boxBody(draft) },
      {
        onSuccess: () => {
          onClose();
          onDone("Box saved.");
        },
        onError: (err) => setErrors(errorsOf(err)),
      },
    );
  };
  return (
    <FormModal open onOpenChange={(v) => !v && onClose()} title="Change the box" description="Its weight and size, as the courier will see them. Couriers settle weight and damage claims on these." submitLabel="Save" pending={save.isPending} error={errors.form} onSubmit={submit}>
      <BoxFields value={draft} onChange={setDraft} errors={errors} disabled={save.isPending} />
    </FormModal>
  );
}

/** The box an order went out in, under Pack and dispatch once it is packed, with Change for the people who pack. */
export function BoxLine({ order, allowed, onDone }: { order: OrderDetail; allowed: boolean; onDone: Done }) {
  const [changing, setChanging] = useState(false);
  if (!order.box && !allowed) return null;
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
      <p className="text-sm text-foreground">
        {order.box ? (
          <>
            Box: {boxText(order.box)}
            <span className="text-muted-foreground">, by {order.box.by || "the team"} {formatStamp(order.box.at)}</span>
          </>
        ) : (
          <span className="text-muted-foreground">No box was recorded when it was packed.</span>
        )}
      </p>
      {allowed ? (
        <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" onClick={() => setChanging(true)}>
          {order.box ? "Change the box" : "Record the box"}
        </Button>
      ) : null}
      {changing ? <ChangeBox order={order} onClose={() => setChanging(false)} onDone={onDone} /> : null}
    </div>
  );
}

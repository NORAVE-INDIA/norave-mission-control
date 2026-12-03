"use client";

import { useId, useRef, useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useSession } from "@/features/auth/components/session-provider";
import { apiUrl } from "@/lib/api/client";
import { formatStamp } from "@/lib/format";

import { type BoxBody, useAddBoxPhoto, useSetBox } from "../api/hooks";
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
    <FormModal open onOpenChange={(v) => !v && onClose()} title={order.box ? "Change the box" : "Record the box"} description="Its weight and size, as the courier will see them. Couriers settle weight and damage claims on these." submitLabel="Save" pending={save.isPending} error={errors.form} onSubmit={submit}>
      <BoxFields value={draft} onChange={setDraft} errors={errors} disabled={save.isPending} />
    </FormModal>
  );
}

/** The longest side a packing photo is sent at, and the most it may weigh after shrinking (the server takes 1 MB). */
const PHOTO_SIDE = 1600;
const PHOTO_MAX_BYTES = 900_000;

/** Makes a phone photo small enough to send: upright, at most PHOTO_SIDE a side, as a JPEG under PHOTO_MAX_BYTES. */
export async function shrinkPhoto(file: Blob): Promise<Blob> {
  const bitmap = await createImageBitmap(file, { imageOrientation: "from-image" }).catch(() => {
    throw new Error("That photo could not be read. Take it again with the phone's camera.");
  });
  const scale = Math.min(1, PHOTO_SIDE / Math.max(bitmap.width, bitmap.height));
  const canvas = document.createElement("canvas");
  canvas.width = Math.round(bitmap.width * scale);
  canvas.height = Math.round(bitmap.height * scale);
  const ctx = canvas.getContext("2d");
  if (!ctx) {
    bitmap.close();
    throw new Error("This browser could not prepare the photo. Try again from the phone's own browser.");
  }
  ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
  bitmap.close();
  for (const quality of [0.82, 0.7, 0.55]) {
    const blob = await new Promise<Blob | null>((done) => canvas.toBlob(done, "image/jpeg", quality));
    if (blob && blob.size <= PHOTO_MAX_BYTES) return blob;
  }
  throw new Error("That photo could not be made small enough. Take it again a little further away.");
}

/** The packing photo: a small preview for people who see the address (the label shows it), and Add or Replace for
 * the people who pack. */
function BoxPhoto({ order, allowed }: { order: OrderDetail; allowed: boolean }) {
  const { can } = useSession();
  const input = useRef<HTMLInputElement>(null);
  const add = useAddBoxPhoto();
  const [error, setError] = useState("");
  const box = order.box;
  if (!box) return null;
  const see = can("orders.view_contact");
  const choose = async (file: File | undefined) => {
    if (!file) return;
    setError("");
    try {
      const photo = await shrinkPhoto(file);
      add.mutate({ id: order.id, photo }, { onError: (err) => setError(errorsOf(err).file || errorsOf(err).form || "The photo did not save.") });
    } catch (err) {
      setError(err instanceof Error ? err.message : "The photo did not save.");
    }
  };
  return (
    <div className="grid gap-2">
      {box.has_photo && see ? (
        <a href={apiUrl(`/v1/orders/${order.id}/box/photo`)} target="_blank" rel="noreferrer" className="w-fit">
          {/* eslint-disable-next-line @next/next/no-img-element -- a private picture from the API, never optimised */}
          <img src={apiUrl(`/v1/orders/${order.id}/box/photo?at=${encodeURIComponent(box.photo_at ?? "")}`)} alt="The packed box" className="h-24 w-auto border border-border object-cover" />
        </a>
      ) : null}
      {box.has_photo ? <p className="text-xs text-muted-foreground">Packing photo by {box.photo_by || "the team"}{box.photo_at ? ` ${formatStamp(box.photo_at)}` : ""}{see ? "" : ". Only people who see the address see it."}</p> : null}
      {allowed ? (
        <div className="flex flex-wrap items-center gap-2">
          <input ref={input} type="file" accept="image/*" capture="environment" className="sr-only" tabIndex={-1} onChange={(e) => {
              const file = e.target.files?.[0];
              e.target.value = ""; // so the same photo can be chosen again after a failed save
              void choose(file);
            }} />
          <Button type="button" variant="outline" className="h-11 px-3 sm:h-9" disabled={add.isPending} onClick={() => input.current?.click()}>
            {add.isPending ? "Saving" : box.has_photo ? "Replace the photo" : "Add a packing photo"}
          </Button>
          {error ? <p role="alert" className="text-xs text-danger">{error}</p> : null}
        </div>
      ) : (
        <p className="text-xs text-muted-foreground">Only owners, admins and operations change the box or add its photo.</p>
      )}
    </div>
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
      <div className="basis-full">
        <BoxPhoto order={order} allowed={allowed} />
      </div>
    </div>
  );
}

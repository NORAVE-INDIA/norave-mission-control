"use client";

import { Hourglass, PackageCheck, Plus, Route, Truck, X } from "lucide-react";
import { useId, useState } from "react";

import { RollText } from "@/components/shared/dropdown/roll-text";
import { BUTTON, Field, Section } from "@/components/shared/form-bits";
import { Button } from "@/components/ui/button";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { arrivalOf, promiseOf, useSaveDelivery, type Courier, type Delivery } from "../api/delivery";

const MAX_COURIERS = 20;

type Props = { delivery: Delivery; canManage: boolean; onSaved: (message: string) => void };

/** Reads a typed number of days; anything else is 0, which the server refuses with a message on the field. */
function days(s: string): number {
  return /^\d{1,2}$/.test(s.trim()) ? Number(s.trim()) : 0;
}

type RowProps = {
  id: string;
  index: number;
  courier: Courier;
  errors: Record<string, string>;
  disabled: boolean;
  canRemove: boolean;
  onChange: (c: Courier, field: keyof Courier) => void;
  onRemove: () => void;
};

/** One courier row: its name, its tracking address and a remove button. */
function CourierRow({ id, index, courier, errors, disabled, canRemove, onChange, onRemove }: RowProps) {
  const key = `couriers.${index}`;
  return (
    <li className="grid grid-cols-[minmax(0,1fr)_auto] items-start gap-x-2 border-t border-border pt-4 first:border-t-0 first:pt-0 md:grid-cols-[minmax(0,14rem)_minmax(0,1fr)_auto] md:gap-x-4">
      <Field id={`${id}-n${index}`} label="Courier" value={courier.name} onChange={(name) => onChange({ ...courier, name }, "name")} error={errors[`${key}.name`]} max={40} disabled={disabled} />
      <Field
        id={`${id}-t${index}`}
        label="Tracking address"
        value={courier.track_url}
        onChange={(track_url) => onChange({ ...courier, track_url }, "track_url")}
        error={errors[`${key}.track_url`]}
        max={300}
        disabled={disabled}
        hint="Optional. Put {number} where the tracking number goes."
        className="col-span-2 row-start-2 md:col-span-1 md:row-start-auto"
      />
      <Button
        type="button"
        variant="ghost"
        size="icon"
        className="col-start-2 row-start-1 mt-6 size-11 sm:size-9 md:col-start-auto md:row-start-auto"
        disabled={disabled || !canRemove}
        aria-label={`Remove ${courier.name || "this courier"}`}
        onClick={onRemove}
      >
        <X aria-hidden strokeWidth={1.5} className="size-4" />
      </Button>
    </li>
  );
}

/** The delivery settings form. Saving makes a new version; orders already paid keep the date they were given. */
export function DeliveryForm({ delivery, canManage, onSaved }: Props) {
  const id = useId();
  const [min, setMin] = useState(String(delivery.ready_min_days));
  const [max, setMax] = useState(String(delivery.ready_max_days));
  const [road, setRoad] = useState(String(delivery.road_days));
  const [cMin, setCMin] = useState(String(delivery.courier_min_days));
  const [cMax, setCMax] = useState(String(delivery.courier_max_days));
  // The day the page opened, so the arrival preview reads like the store today without moving while typing.
  const [today] = useState(() => new Date());
  const [couriers, setCouriers] = useState<Courier[]>(delivery.couriers);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const save = useSaveDelivery();
  const busy = save.isPending;
  const locked = !canManage || busy;
  // Typing in a field clears its message. Removing a row moves the rows below it up, so every row message goes.
  const clear = (key: string) => setErrors((old) => (old[key] ? { ...old, [key]: "" } : old));
  const clearRows = () => setErrors((old) => Object.fromEntries(Object.entries(old).filter(([k]) => !k.startsWith("couriers."))));
  const lo = days(min);
  const hi = days(max);
  const cLo = days(cMin);
  const cHi = days(cMax);
  const arrival = lo > 0 && hi >= lo && cLo > 0 && cHi >= cLo ? arrivalOf(today, [lo, hi], [cLo, cHi]) : null;

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    setErrors({});
    save
      .mutateAsync({ ready_min_days: lo, ready_max_days: hi, road_days: days(road), courier_min_days: cLo, courier_max_days: cHi, couriers })
      .then((d) => onSaved(d.version !== delivery.version ? `Saved as version ${d.version}. Orders already paid keep the date they were given.` : "Nothing changed."))
      .catch((err: unknown) => setErrors(err instanceof ApiError && err.fields ? err.fields : { form: `That did not save. ${errorMessage(err)}` }));
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-5">
      {canManage ? null : <p className="border border-border bg-surface px-4 py-3 text-sm text-foreground">Only owners and admins change delivery settings.</p>}
      <fieldset disabled={locked} className="m-0 grid min-w-0 gap-5 border-0 p-0">
        <Section title="Ready to ship" icon={PackageCheck} text="How many working days a piece in stock takes to leave us. Working days are Monday to Saturday.">
          <div className="grid gap-x-4 sm:grid-cols-2">
            <Field id={`${id}-min`} label="From" value={min} onChange={(v) => (setMin(v), clear("ready_min_days"))} error={errors.ready_min_days} max={2} inputMode="numeric" hint="Working days, 1 to 30." />
            <Field id={`${id}-max`} label="To" value={max} onChange={(v) => (setMax(v), clear("ready_max_days"))} error={errors.ready_max_days} max={2} inputMode="numeric" hint="Each order gets the last of these days as its leave-by date." />
          </div>
          <p className="border border-border bg-surface px-4 py-3 text-sm text-foreground">Shoppers read: {lo > 0 && hi >= lo ? promiseOf(lo, hi) : "fix the days above"}</p>
        </Section>

        <Section title="With the courier" icon={Route} text="How many working days the courier takes once a piece leaves us. The store adds them to the days above to tell shoppers when a piece arrives.">
          <div className="grid gap-x-4 sm:grid-cols-2">
            <Field id={`${id}-cmin`} label="Quickest" value={cMin} onChange={(v) => (setCMin(v), clear("courier_min_days"))} error={errors.courier_min_days} max={2} inputMode="numeric" hint="Working days, 1 to 30." />
            <Field id={`${id}-cmax`} label="Slowest" value={cMax} onChange={(v) => (setCMax(v), clear("courier_max_days"))} error={errors.courier_max_days} max={2} inputMode="numeric" hint="Working days, 1 to 30. Sets the far end of the dates." />
          </div>
          <p className="flex flex-wrap items-baseline gap-x-1 border border-border bg-surface px-4 py-3 text-sm text-foreground">
            {arrival ? (
              <>
                Bought today, shoppers read: Arrives between <RollText text={arrival[0]} direction={1} animate /> and <RollText text={arrival[1]} direction={1} animate />
              </>
            ) : (
              "Shoppers read: fix the days above"
            )}
          </p>
        </Section>

        <Section title="Long on the road" icon={Hourglass} text="A parcel on its way this many days without a delivery is marked in On its way and on the dashboard, and the team gets a dot.">
          <div className="grid gap-x-4 sm:grid-cols-2">
            <Field id={`${id}-road`} label="After" value={road} onChange={(v) => (setRoad(v), clear("road_days"))} error={errors.road_days} max={2} inputMode="numeric" hint="Days, 3 to 30." />
          </div>
        </Section>

        <Section
          title="Couriers"
          icon={Truck}
          text="Picked when an order is dispatched. A tracking address lets the shopper follow the parcel."
          action={
            <Button type="button" variant="outline" className={cn(BUTTON, "gap-2")} disabled={locked || couriers.length >= MAX_COURIERS} onClick={() => setCouriers((old) => [...old, { name: "", track_url: "" }])}>
              <Plus aria-hidden strokeWidth={1.5} className="size-4" />
              Add courier
            </Button>
          }
        >
          {errors.couriers ? <p className="text-xs text-danger">{errors.couriers}</p> : null}
          <ul className="m-0 grid list-none gap-4 p-0">
            {couriers.map((c, i) => (
              <CourierRow
                key={i}
                id={id}
                index={i}
                courier={c}
                errors={errors}
                disabled={locked}
                canRemove={couriers.length > 1}
                onChange={(next, field) => {
                  setCouriers((old) => old.map((o, j) => (j === i ? next : o)));
                  clear(`couriers.${i}.${field}`);
                }}
                onRemove={() => {
                  setCouriers((old) => old.filter((_, j) => j !== i));
                  clearRows();
                }}
              />
            ))}
          </ul>
        </Section>
      </fieldset>

      {errors.form ? (
        <p role="alert" className="text-sm text-danger">
          {errors.form}
        </p>
      ) : null}
      {canManage ? (
        <div className="sticky bottom-0 -mx-4 flex justify-end border-t border-border bg-background/95 px-4 py-3 backdrop-blur-md sm:-mx-6 sm:px-6 lg:-mx-8 lg:px-8">
          <Button type="submit" className={cn(BUTTON, "w-full sm:w-auto")} disabled={busy}>
            {busy ? "Saving" : "Save"}
          </Button>
        </div>
      ) : null}
    </form>
  );
}

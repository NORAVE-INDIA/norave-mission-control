"use client";

import { PackageCheck } from "lucide-react";
import { useId, useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { TitleIcon } from "@/components/shared/title-icon";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { errorMessage } from "@/lib/api/client";

import { usePackMany, usePrintTogether } from "../api/hooks";
import type { OrderRow, PackManyResult } from "../api/schemas";
import { BoxFields, boxBody, type BoxDraft, EMPTY_BOX } from "./order-box";
import { type Errors, errorsOf } from "./order-parts";

/** Batch day (13b-4): many orders in To pack chosen and packed at once into the same kind of box. Each order is packed
 * on its own on the server, so one refused order says why and never stops the rest. */

/** At most this many orders go together, as the server takes. */
export const MAX_TOGETHER = 50;

const pieces = (n: number) => (n === 1 ? "1 piece" : `${n} pieces`);

/** Above the list once an order is chosen: how many, and what can be done with them. */
export function ChosenBar({
  count,
  onPack,
  onAll,
  onClear,
}: {
  count: number;
  onPack: () => void;
  onAll: () => void;
  onClear: () => void;
}) {
  return (
    <div
      role="region"
      aria-label="Chosen orders"
      className="mb-3 flex flex-wrap items-center gap-2 border border-border bg-muted/40 px-3 py-2"
    >
      <span className="mr-auto text-sm text-foreground tabular-nums">
        {count === 1 ? "1 order chosen" : `${count} orders chosen`}
      </span>
      <Button
        type="button"
        variant="ghost"
        className="h-11 px-3 sm:h-9"
        onClick={onAll}
      >
        Choose all on this page
      </Button>
      <Button
        type="button"
        variant="ghost"
        className="h-11 px-3 sm:h-9"
        onClick={onClear}
      >
        Clear
      </Button>
      <Button
        type="button"
        className="h-11 px-4 sm:h-9"
        onClick={onPack}
        disabled={count > MAX_TOGETHER}
      >
        {count > MAX_TOGETHER
          ? `Choose up to ${MAX_TOGETHER}`
          : "Pack the chosen"}
      </Button>
    </div>
  );
}

/** Tick each order as its box is closed, give the box once for all of them, then Mark packed for all. */
export function PackTogether({
  orders,
  onClose,
  onDone,
}: {
  orders: OrderRow[];
  onClose: () => void;
  onDone: (results: PackManyResult[]) => void;
}) {
  const id = useId();
  const [ticked, setTicked] = useState<Set<string>>(() => new Set());
  const [box, setBox] = useState<BoxDraft>(EMPTY_BOX);
  const [errors, setErrors] = useState<Errors>({});
  const pack = usePackMany();
  const all = orders.length > 0 && orders.every((o) => ticked.has(o.id));
  const boxFilled = Object.values(box).every((s) => s.trim() !== "");
  const tick = (oid: string, on: boolean) =>
    setTicked((cur) => {
      const next = new Set(cur);
      if (on) next.add(oid);
      else next.delete(oid);
      return next;
    });
  const submit = () => {
    setErrors({});
    pack.mutate(
      {
        orders: orders.map((o) => ({ id: o.id, version: o.version })),
        box: boxBody(box),
      },
      {
        onSuccess: (out) => onDone(out.orders),
        onError: (err) => setErrors(errorsOf(err)),
      },
    );
  };
  return (
    <FormModal
      open
      onOpenChange={(v) => !v && !pack.isPending && onClose()}
      title={
        orders.length === 1 ? "Pack 1 order" : `Pack ${orders.length} orders`
      }
      description="Tick each order as its box is closed. The box below is kept on every one of them; change one later on its page."
      submitLabel={
        orders.length === 1 ? "Mark 1 packed" : `Mark ${orders.length} packed`
      }
      savingLabel="Packing"
      pending={pack.isPending}
      submitDisabled={!all || !boxFilled}
      error={errors.form}
      onSubmit={submit}
    >
      <fieldset className="m-0 grid gap-2 border-0 p-0">
        <legend className="mb-2 text-sm text-foreground">In the box</legend>
        <ul
          aria-label="Orders to pack"
          className="grid max-h-64 gap-1 overflow-y-auto"
        >
          {orders.map((o) => (
            <li key={o.id}>
              <label
                htmlFor={`${id}-${o.id}`}
                className="flex min-h-11 cursor-pointer items-center gap-3 border-b border-border py-2 last:border-b-0"
              >
                <Checkbox
                  id={`${id}-${o.id}`}
                  checked={ticked.has(o.id)}
                  disabled={pack.isPending}
                  onCheckedChange={(v) => tick(o.id, v === true)}
                />
                <span className="grid min-w-0">
                  <span className="text-sm text-foreground tabular-nums">
                    {o.number}
                  </span>
                  <span className="truncate text-xs text-muted-foreground">
                    {[o.shopper, pieces(o.pieces)].filter(Boolean).join(", ")}
                  </span>
                </span>
              </label>
            </li>
          ))}
        </ul>
        {!all ? (
          <p className="text-xs text-muted-foreground">
            Mark packed opens when every order is ticked.
          </p>
        ) : null}
      </fieldset>
      <BoxFields
        value={box}
        onChange={setBox}
        errors={errors}
        disabled={pack.isPending}
      />
    </FormModal>
  );
}

/** The packed orders' papers, each kind in one file: the invoices, and the box labels on A4 or a label printer. */
function PrintTogether({ ids }: { ids: string[] }) {
  const print = usePrintTogether();
  const kinds = [
    { what: "invoices", label: "Print the invoices" },
    { what: "a4", label: "Labels on A4" },
    { what: "4x6", label: "Labels on the label printer" },
  ] as const;
  return (
    <div className="mb-3 grid gap-2">
      <div className="flex flex-wrap gap-2">
        {kinds.map((k) => (
          <Button
            key={k.what}
            type="button"
            variant="outline"
            className="h-11 px-4 sm:h-9"
            disabled={print.isPending}
            onClick={() => print.mutate({ what: k.what, ids })}
          >
            {print.isPending && print.variables?.what === k.what
              ? "Preparing"
              : k.label}
          </Button>
        ))}
      </div>
      {print.error ? (
        <p role="alert" className="text-sm text-danger">
          {errorMessage(print.error)}
        </p>
      ) : null}
    </div>
  );
}

/** After packing together: how many were packed, and each refused order with why, to open and put right. */
export function PackOutcome({
  results,
  orders,
  onOpen,
  onClose,
}: {
  results: PackManyResult[];
  orders: OrderRow[];
  onOpen: (id: string) => void;
  onClose: () => void;
}) {
  const number = (oid: string) =>
    orders.find((o) => o.id === oid)?.number ?? "An order";
  const packed = results.filter((r) => r.packed).length;
  const refused = results.filter((r) => !r.packed);
  return (
    <section
      aria-label="Packed together"
      role="status"
      className="mb-4 border border-border p-4"
    >
      <h2 className="mb-2 flex items-center gap-2 text-sm font-medium text-foreground">
        <TitleIcon icon={PackageCheck} />
        {packed === 1 ? "1 order packed" : `${packed} orders packed`}
        {refused.length > 0 ? `, ${refused.length} not packed` : ""}
      </h2>
      {refused.length > 0 ? (
        <ul aria-label="Not packed" className="mb-3 grid gap-1">
          {refused.map((r) => (
            <li
              key={r.id}
              className="flex flex-wrap items-baseline gap-x-2 text-sm"
            >
              <button
                type="button"
                className="font-medium text-foreground tabular-nums underline-offset-4 hover:underline"
                onClick={() => onOpen(r.id)}
              >
                {number(r.id)}
              </button>
              <span className="text-muted-foreground">{r.message}</span>
            </li>
          ))}
        </ul>
      ) : null}
      <p className="mb-3 text-sm text-muted-foreground">
        {packed > 0
          ? "They wait in Packed to be dispatched. Their invoices are issued: print them and the box labels here."
          : "Nothing was packed."}
      </p>
      {packed > 0 ? (
        <PrintTogether ids={results.filter((r) => r.packed).map((r) => r.id)} />
      ) : null}
      <Button
        type="button"
        variant="outline"
        className="h-11 px-4 sm:h-9"
        onClick={onClose}
      >
        Done
      </Button>
    </section>
  );
}

"use client";

import { type LucideIcon, PackageCheck } from "lucide-react";
import { useId, useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { TitleIcon } from "@/components/shared/title-icon";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { errorMessage } from "@/lib/api/client";

import { usePackMany, usePrintTogether, useShiprocketFile } from "../api/hooks";
import type { OrderRow, PackManyResult } from "../api/schemas";
import { BoxFields, boxBody, type BoxDraft, EMPTY_BOX } from "./order-box";
import { type Errors, errorsOf, GiftMark } from "./order-parts";

/** Batch day (13b-4): many orders chosen in To pack and packed at once into the same kind of box, then their papers
 * printed together; in Packed, the chosen ones downloaded as Shiprocket's bulk order file. Each order is packed on its
 * own on the server, so one refused order says why and never stops the rest. */

/** At most this many orders go together, as the server takes. */
export const MAX_TOGETHER = 50;

const pieces = (n: number) => (n === 1 ? "1 piece" : `${n} pieces`);

/** Above the list once an order is chosen: how many, Choose all and Clear, then what the list can do with them. */
export function ChosenBar({ count, onAll, onClear, children }: { count: number; onAll: () => void; onClear: () => void; children: React.ReactNode }) {
  return (
    <div role="region" aria-label="Chosen orders" className="mb-3 grid gap-2 border border-border bg-muted/40 px-3 py-2">
      <div className="flex flex-wrap items-center gap-2">
        <span className="mr-auto text-sm text-foreground tabular-nums">{count === 1 ? "1 order chosen" : `${count} orders chosen`}</span>
        <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" onClick={onAll}>
          Choose all on this page
        </Button>
        <Button type="button" variant="ghost" className="h-11 px-3 sm:h-9" onClick={onClear}>
          Clear
        </Button>
      </div>
      {count > MAX_TOGETHER ? <p className="text-sm text-danger">Choose up to {MAX_TOGETHER} orders at a time.</p> : children}
    </div>
  );
}

/** To pack's action: open the Pack dialog for the chosen orders. */
export function PackChosen({ onPack }: { onPack: () => void }) {
  return (
    <div className="flex flex-wrap justify-end gap-2">
      <Button type="button" className="h-11 px-4 sm:h-9" onClick={onPack}>
        Pack the chosen
      </Button>
    </div>
  );
}

/** Packed's actions: book the chosen orders with Shiprocket (5a3), or Shiprocket's bulk order file for them, and
 * their papers printed again. */
export function ShipChosen({ ids, canContact, onBook }: { ids: string[]; canContact: boolean; onBook: () => void }) {
  const file = useShiprocketFile();
  return (
    <div className="grid gap-2">
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" className="h-11 px-4 sm:h-9" onClick={onBook}>
          Book with Shiprocket
        </Button>
        <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={!canContact || file.isPending} onClick={() => file.mutate(ids)}>
          {file.isPending ? "Preparing" : "Download for Shiprocket"}
        </Button>
      </div>
      {!canContact ? <p className="text-right text-xs text-muted-foreground">The Shiprocket file holds shoppers&apos; addresses, so only people who may see them download it.</p> : null}
      {file.error ? <p role="alert" className="text-sm text-danger">{errorMessage(file.error)}</p> : null}
      <PrintTogether ids={ids} />
    </div>
  );
}

/** Tick each order as its box is closed, give the box once for all of them, then Mark packed for all. */
export function PackTogether({ orders, onClose, onDone }: { orders: OrderRow[]; onClose: () => void; onDone: (results: PackManyResult[]) => void }) {
  const id = useId();
  const [ticked, setTicked] = useState<Set<string>>(() => new Set());
  const [box, setBox] = useState<BoxDraft>(EMPTY_BOX);
  const [errors, setErrors] = useState<Errors>({});
  const pack = usePackMany();
  const all = orders.length > 0 && orders.every((o) => ticked.has(o.id));
  const boxFilled = Object.values(box).every((s) => s.trim() !== "");
  const gifts = orders.filter((o) => o.gift).length;
  const tick = (oid: string, on: boolean) =>
    setTicked((cur) => {
      const next = new Set(cur);
      if (on) next.add(oid);
      else next.delete(oid);
      return next;
    });
  const submit = () => {
    setErrors({});
    pack.mutate({ orders: orders.map((o) => ({ id: o.id, version: o.version })), box: boxBody(box) }, { onSuccess: (out) => onDone(out.orders), onError: (err) => setErrors(errorsOf(err)) });
  };
  return (
    <FormModal
      open
      onOpenChange={(v) => !v && !pack.isPending && onClose()}
      title={orders.length === 1 ? "Pack 1 order" : `Pack ${orders.length} orders`}
      description="Tick each order as its box is closed. The box below is kept on every one of them; change one later on its page."
      submitLabel={orders.length === 1 ? "Mark 1 packed" : `Mark ${orders.length} packed`}
      savingLabel="Packing"
      pending={pack.isPending}
      submitDisabled={!all || !boxFilled}
      error={errors.form}
      onSubmit={submit}
    >
      <fieldset className="m-0 grid gap-2 border-0 p-0">
        <legend className="mb-2 text-sm text-foreground">In the box</legend>
        <ul aria-label="Orders to pack" className="grid max-h-64 gap-1 overflow-y-auto">
          {orders.map((o) => (
            <li key={o.id}>
              <label htmlFor={`${id}-${o.id}`} className="flex min-h-11 cursor-pointer items-center gap-3 border-b border-border py-2 last:border-b-0">
                <Checkbox id={`${id}-${o.id}`} checked={ticked.has(o.id)} disabled={pack.isPending} onCheckedChange={(v) => tick(o.id, v === true)} />
                <span className="grid min-w-0">
                  <span className="flex items-center gap-2 text-sm text-foreground tabular-nums">
                    {o.number}
                    {o.gift ? <GiftMark /> : null}
                  </span>
                  <span className="truncate text-xs text-muted-foreground">{[o.shopper, pieces(o.pieces)].filter(Boolean).join(", ")}</span>
                </span>
              </label>
            </li>
          ))}
        </ul>
        {gifts > 0 ? (
          <p className="border-l-2 border-foreground pl-3 text-sm text-foreground">
            {gifts === 1 ? "One is a gift" : `${gifts} are gifts`}: no prices go in {gifts === 1 ? "its box" : "their boxes"}, the invoice travels in a sleeve outside, and a gift card prints from the order&apos;s page.
          </p>
        ) : null}
        {!all ? <p className="text-xs text-muted-foreground">Mark packed opens when every order is ticked.</p> : null}
      </fieldset>
      <BoxFields value={box} onChange={setBox} errors={errors} disabled={pack.isPending} />
    </FormModal>
  );
}

/** The chosen orders' papers, each kind in one file: the invoices, and the box labels on A4 or a label printer. */
function PrintTogether({ ids }: { ids: string[] }) {
  const print = usePrintTogether();
  const kinds = [
    { what: "invoices", label: "Print the invoices" },
    { what: "a4", label: "Labels on A4" },
    { what: "4x6", label: "Labels on the label printer" },
  ] as const;
  return (
    <div className="grid gap-2">
      <div className="flex flex-wrap justify-end gap-2">
        {kinds.map((k) => (
          <Button key={k.what} type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={print.isPending} onClick={() => print.mutate({ what: k.what, ids })}>
            {print.isPending && print.variables?.what === k.what ? "Preparing" : k.label}
          </Button>
        ))}
      </div>
      {print.error ? <p role="alert" className="text-sm text-danger">{errorMessage(print.error)}</p> : null}
    </div>
  );
}

/** After a batch action (packing or booking together): what happened, each refused order with why (a tap opens it),
 * what follows, the papers when there are any, and Done. */
export function BatchOutcome({ label, icon, title, refused, refusedLabel, number, onOpen, note, onClose, children }: {
  label: string;
  icon: LucideIcon;
  title: string;
  refused: { id: string; message?: string }[];
  refusedLabel: string;
  number: (id: string) => string;
  onOpen: (id: string) => void;
  note: React.ReactNode;
  onClose: () => void;
  children?: React.ReactNode;
}) {
  return (
    <section aria-label={label} role="status" className="mb-4 border border-border p-4">
      <h2 className="mb-2 flex items-center gap-2 text-sm font-medium text-foreground">
        <TitleIcon icon={icon} />
        {title}
      </h2>
      {refused.length > 0 ? (
        <ul aria-label={refusedLabel} className="mb-3 grid gap-1">
          {refused.map((r) => (
            <li key={r.id} className="text-sm text-muted-foreground">
              <Named number={number(r.id)} message={r.message ?? ""} onOpen={() => onOpen(r.id)} />
            </li>
          ))}
        </ul>
      ) : null}
      <div className="mb-3 grid gap-1 text-sm text-muted-foreground">{note}</div>
      {children ? <div className="mb-3">{children}</div> : null}
      <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={onClose}>
        Done
      </Button>
    </section>
  );
}

/** A refused order and why. The server's reason usually names the order, so its number there becomes the link and
 * is said once; otherwise the link comes first. */
function Named({ number, message, onOpen }: { number: string; message: string; onOpen: () => void }) {
  const link = (
    <button type="button" className="font-medium text-foreground tabular-nums underline-offset-4 hover:underline" onClick={onOpen}>
      {number}
    </button>
  );
  const at = message.indexOf(number);
  if (at < 0) {
    return (
      <>
        {link} {message}
      </>
    );
  }
  return (
    <>
      {message.slice(0, at)}
      {link}
      {message.slice(at + number.length)}
    </>
  );
}

/** After packing together: how many were packed, and each refused order with why, to open and put right. */
export function PackOutcome({ results, orders, onOpen, onClose }: { results: PackManyResult[]; orders: OrderRow[]; onOpen: (id: string) => void; onClose: () => void }) {
  const number = (oid: string) => orders.find((o) => o.id === oid)?.number ?? "An order";
  const packed = results.filter((r) => r.packed);
  const refused = results.filter((r) => !r.packed);
  return (
    <BatchOutcome
      label="Packed together"
      icon={PackageCheck}
      title={
        packed.length === 0
          ? `${refused.length === 1 ? "1 order" : `${refused.length} orders`} not packed`
          : `${packed.length === 1 ? "1 order packed" : `${packed.length} orders packed`}${refused.length > 0 ? `, ${refused.length} not packed` : ""}`
      }
      refused={refused}
      refusedLabel="Not packed"
      number={number}
      onOpen={onOpen}
      note={<p>{packed.length > 0 ? "They wait in Packed to be dispatched. Their invoices are issued: print them and the box labels here." : "Nothing was packed."}</p>}
      onClose={onClose}
    >
      {packed.length > 0 ? <PrintTogether ids={packed.map((r) => r.id)} /> : null}
    </BatchOutcome>
  );
}

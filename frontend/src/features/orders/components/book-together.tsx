"use client";

import { Truck } from "lucide-react";
import { useState } from "react";

import { FormModal } from "@/components/shared/form-modal";
import { errorMessage } from "@/lib/api/client";

import { useBookMany } from "../api/hooks";
import type { BookManyResult, OrderRow } from "../api/schemas";
import { BatchOutcome } from "./pack-together";

/** Batch day (5a3): the chosen packed orders booked with Shiprocket at once, each with Shiprocket's suggested courier
 * for its pin code, one by one on the server so one refused order says why and never stops the rest. */

export type Booked = { results: BookManyResult[]; left: string[]; stopped: string; orders: OrderRow[] };

const ordersWord = (n: number) => (n === 1 ? "1 order" : `${n} orders`);
const waiting = (n: number) => (n === 1 ? "1 order waits" : `${n} orders wait`);

/** Says what booking costs and does, lists the orders, then books them, counting as it goes. */
export function BookTogether({ orders, onClose, onDone }: { orders: OrderRow[]; onClose: () => void; onDone: (out: Booked) => void }) {
  const book = useBookMany();
  const [tried, setTried] = useState(0);
  const submit = () => {
    setTried(0);
    book.mutate({ orders: orders.map((o) => ({ id: o.id, version: o.version })), onProgress: setTried }, { onSuccess: (out) => onDone({ ...out, orders }) });
  };
  return (
    <FormModal
      open
      onOpenChange={(v) => !v && !book.isPending && onClose()}
      title={`Book ${ordersWord(orders.length)} with Shiprocket`}
      description="Each goes with Shiprocket's suggested courier for its pin code. The courier's price comes out of the Shiprocket wallet, the pickup is asked for, and each shopper is emailed the tracking."
      submitLabel={`Book ${ordersWord(orders.length)}`}
      savingLabel={tried > 0 ? `Booking ${tried} of ${orders.length} done` : "Booking"}
      pending={book.isPending}
      error={book.error ? errorMessage(book.error) : null}
      onSubmit={submit}
    >
      <ul aria-label="Orders to book" className="grid max-h-64 gap-1 overflow-y-auto">
        {orders.map((o) => (
          <li key={o.id} className="grid min-h-11 content-center border-b border-border py-2 last:border-b-0">
            <span className="text-sm text-foreground tabular-nums">{o.number}</span>
            {o.shopper ? <span className="truncate text-xs text-muted-foreground">{o.shopper}</span> : null}
          </li>
        ))}
      </ul>
      <p className="text-xs text-muted-foreground">Keep this open while it books. An order Shiprocket refuses stays in Packed and says why.</p>
    </FormModal>
  );
}

/** After booking together: how many went, each refused order with why, and the rest left when Shiprocket stopped. */
export function BookOutcome({ out, onOpen, onClose }: { out: Booked; onOpen: (id: string) => void; onClose: () => void }) {
  const number = (oid: string) => out.orders.find((o) => o.id === oid)?.number ?? "An order";
  const booked = out.results.filter((r) => r.booked);
  // The order a stop happened on says the stop itself; it is said once, below.
  const refused = out.results.filter((r) => !r.booked && r.message !== out.stopped);
  const notBooked = out.results.length - booked.length + out.left.length;
  return (
    <BatchOutcome
      label="Booked together"
      icon={Truck}
      title={booked.length === 0 ? `${ordersWord(notBooked)} not booked` : `${ordersWord(booked.length)} booked${notBooked > 0 ? `, ${notBooked} not booked` : ""}`}
      refused={refused}
      refusedLabel="Not booked"
      number={number}
      onOpen={onOpen}
      note={
        <>
          {out.stopped ? (
            <p role="alert" className="text-danger">
              {out.stopped} {waiting(notBooked - refused.length)} in Packed.
            </p>
          ) : out.left.length > 0 ? (
            <p role="alert" className="text-danger">
              There was not time to book every order. {waiting(out.left.length)} in Packed: choose them and book again.
            </p>
          ) : null}
          <p>
            {booked.length > 0
              ? "They are On its way and each shopper is emailed the tracking. Print each label from its order, or all of them in Shiprocket. A pickup that was not booked shows on its order with a dot."
              : "Nothing was booked."}
          </p>
        </>
      }
      onClose={onClose}
    />
  );
}

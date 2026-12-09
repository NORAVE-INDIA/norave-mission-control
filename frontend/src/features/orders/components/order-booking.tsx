"use client";

import { ExternalLink } from "lucide-react";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { ChoiceCards } from "@/features/site/components/choice-cards";
import { formatDateIst } from "@/lib/format";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { useBookingStep, useCourierChoice } from "../api/hooks";
import type { CourierChoice, OrderDetail } from "../api/schemas";
import { type Done, errorsOf } from "./order-parts";

/** Book with Shiprocket on a packed order (5a2): the couriers that take the parcel, Shiprocket's pick first, and one
 * tap that books, dispatches and asks for the pickup. Dispatch by hand stays below it for any other courier. */

const BUTTON = "h-11 px-4 sm:h-9";

function days(n: number): string {
  return n === 1 ? "1 day" : `${n} days`;
}

/** The couriers in the order to show: Shiprocket's pick first, then the rest as Shiprocket listed them. */
export function courierOrder(c: CourierChoice): CourierChoice["list"] {
  return [...c.list].sort((a, b) => Number(b.id === c.recommended) - Number(a.id === c.recommended));
}

/** The loading couriers, shaped like the cards they become. */
export function CourierChoiceSkeleton() {
  return (
    <div aria-hidden className="grid gap-2 sm:grid-cols-2">
      {[0, 1, 2].map((i) => (
        <div key={i} className="grid gap-2 border border-border p-3">
          <Skeleton className={cn("h-4", skeletonWidth(i))} />
          <Skeleton className={cn("h-3", skeletonWidth(i + 3))} />
        </div>
      ))}
    </div>
  );
}

export function BookShiprocket({ order, onDone }: { order: OrderDetail; onDone: Done }) {
  const choice = useCourierChoice(order.id, true);
  const book = useBookingStep<{ courier_id: number; version: number }>("book");
  const [picked, setPicked] = useState<number | null>(null);
  const [error, setError] = useState("");
  const data = choice.data;
  const list = data ? courierOrder(data) : [];
  const chosen = list.find((c) => c.id === picked) ?? list[0];
  const submit = () => {
    if (!chosen) return;
    setError("");
    book.mutate(
      { id: order.id, body: { courier_id: chosen.id, version: order.version } },
      {
        onSuccess: () => onDone(`Booked with ${chosen.name}. Dispatched, and the shopper is emailed the tracking.`),
        onError: (e) => {
          setError(errorsOf(e).form || "The booking did not go through. Try again.");
          void choice.refetch(); // prices or couriers may have changed
        },
      },
    );
  };
  return (
    <div className="grid gap-3">
      <h4 className="text-sm font-medium text-foreground">Book with Shiprocket</h4>
      {choice.isPending ? <CourierChoiceSkeleton /> : null}
      {choice.isError ? (
        <div className="grid justify-items-start gap-2">
          <p role="alert" className="text-sm text-danger">{errorsOf(choice.error).form || "The couriers could not be read."}</p>
          <Button type="button" variant="outline" className={BUTTON} disabled={choice.isFetching} onClick={() => void choice.refetch()}>
            {choice.isFetching ? "Trying" : "Try again"}
          </Button>
        </div>
      ) : null}
      {data && list.length === 0 ? <p className="text-sm text-danger">No courier takes a parcel to this pin code. Check the address with the shopper.</p> : null}
      {data && chosen ? (
        <>
          <ChoiceCards
            legend="Courier"
            hint="Every courier that takes this parcel to the shopper's pin code. Shiprocket's pick comes first."
            options={list.map((c) => ({ key: String(c.id), name: c.name, note: c.id === data.recommended ? "Shiprocket's pick" : undefined }))}
            value={String(chosen.id)}
            disabled={book.isPending}
            onPick={(k) => setPicked(Number(k))}
            sample={(o) => {
              const c = list.find((x) => String(x.id) === o.key);
              return c ? (
                <span className="text-xs text-muted-foreground tabular-nums">
                  {formatPaise(c.rate_paise)}, {c.days > 0 ? `on the road ${days(c.days)}` : "no estimate"}, rated {c.rating.toFixed(1)} of 5
                </span>
              ) : null;
            }}
          />
          {data.wallet_paise !== null ? (
            <p className={cn("text-sm", data.wallet_paise < chosen.rate_paise ? "text-danger" : "text-muted-foreground")}>
              Shiprocket wallet: <span className="tabular-nums">{formatPaise(data.wallet_paise)}</span>.
              {data.wallet_paise < chosen.rate_paise ? " Too low for this courier. Add money in Shiprocket first." : " Booking takes the courier's price from it."}
            </p>
          ) : null}
          {data.refused ? <p className="text-sm text-muted-foreground">{data.refused}</p> : null}
          {error ? <p role="alert" className="text-sm text-danger">{error}</p> : null}
          {!data.refused ? (
            <Button type="button" className={cn(BUTTON, "justify-self-start")} disabled={book.isPending || choice.isFetching} onClick={submit}>
              {book.isPending ? "Booking" : `Book with ${chosen.name}`}
            </Button>
          ) : null}
          {book.isPending ? <p className="text-xs text-muted-foreground">Shiprocket takes a few seconds. Keep this open.</p> : null}
        </>
      ) : null}
      <p className="border-t border-border pt-3 text-xs text-muted-foreground">Or dispatch by hand with any courier:</p>
    </div>
  );
}

/** The booking on the order: courier, pickup, the label, and what can still be done with it. */
export function BookingFacts({ order, allowed, onDone }: { order: OrderDetail; allowed: boolean; onDone: Done }) {
  const b = order.booking;
  const pickup = useBookingStep<Record<string, never>>("pickup");
  const cancel = useBookingStep<Record<string, never>>("cancel");
  const [error, setError] = useState("");
  if (!b) return null;
  const busy = pickup.isPending || cancel.isPending;
  const run = (step: typeof pickup, said: string) => {
    setError("");
    step.mutate({ id: order.id, body: {} }, { onSuccess: () => onDone(said), onError: (e) => setError(errorsOf(e).form || "That did not go through. Try again.") });
  };
  return (
    <div className="grid gap-2 border-l-2 border-border pl-3 text-sm">
      <p className="text-foreground">
        {b.courier ? `Booked with Shiprocket: ${b.courier}${b.days ? `, about ${days(b.days)} on the road` : ""}.` : "A Shiprocket booking was started but has no tracking number yet."}
      </p>
      {b.cancellable && b.courier ? (
        <p className="text-muted-foreground">This order did not leave with this booking. Cancel it to give the courier&apos;s price back to the Shiprocket wallet.</p>
      ) : b.cancellable ? (
        <p className="text-muted-foreground">Nothing was charged yet. Book again to go on, or cancel it.</p>
      ) : b.pickup_error ? (
        <p role="alert" className="text-danger">{b.pickup_error}</p>
      ) : b.pickup_on ? (
        <p className="text-muted-foreground">Pickup on {formatDateIst(new Date(b.pickup_on))}.</p>
      ) : b.courier ? (
        <p className="text-muted-foreground">Pickup asked for.</p>
      ) : null}
      {b.busy ? <p className="text-muted-foreground">Someone is booking it now.</p> : null}
      {error ? <p role="alert" className="text-danger">{error}</p> : null}
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        {b.label_url && !b.cancellable ? (
          <a href={b.label_url} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center gap-1.5 text-foreground underline underline-offset-4 sm:min-h-9">
            Print the label <ExternalLink aria-hidden strokeWidth={1.5} className="size-3.5" />
          </a>
        ) : null}
        {allowed && b.pickup_error && !b.cancellable ? (
          <Button type="button" variant="outline" className={BUTTON} disabled={busy} onClick={() => run(pickup, "Pickup booked.")}>
            {pickup.isPending ? "Asking" : "Ask for the pickup again"}
          </Button>
        ) : null}
        {allowed && b.cancellable ? (
          <Button type="button" variant="outline" className={BUTTON} disabled={busy || b.busy} onClick={() => run(cancel, "Booking cancelled in Shiprocket. The wallet gets the courier's price back.")}>
            {cancel.isPending ? "Cancelling" : "Cancel the booking"}
          </Button>
        ) : null}
      </div>
      {!allowed && (b.pickup_error || b.cancellable) ? <p className="text-xs text-muted-foreground">Only owners, admins and operations book couriers.</p> : null}
    </div>
  );
}

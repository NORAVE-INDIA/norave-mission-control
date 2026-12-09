"use client";

import { useId, useState } from "react";

import { DateField } from "@/components/shared/date-field";
import { FormModal } from "@/components/shared/form-modal";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError } from "@/lib/api/client";
import { formatDay } from "@/lib/format";

import { useReturnPickup } from "../api/hooks";
import type { OrderDetail } from "../api/schemas";
import { CourierFields } from "./order-fulfil";
import { type Done, type Errors, errorsOf, FieldNote } from "./order-parts";

/** The return pickup (5b3) on an approved request: book it with Shiprocket or type one booked by hand, then see who
 * collects it, when, and its tracking number, and ask Shiprocket again when the pickup itself was not booked. */

const BUTTON = "h-11 px-4 sm:h-9";
type Request = OrderDetail["returns"][number];

/** The pickup in a sentence for the team: who collects it and when, or who picked it up once it left the shopper. */
export function pickupText(p: NonNullable<Request["pickup"]>, state: Request["state"] = "pickup_booked"): string {
  if (!p.tracking) return "A Shiprocket booking was started but has no tracking number yet. Book again to go on.";
  if (state !== "approved" && state !== "pickup_booked") return `${p.courier || "The courier"} picked it up.`;
  const when = p.pickup_on ? `on ${formatDay(p.pickup_on)}` : "on a day not known yet";
  return `${p.courier || "The courier"} collects it ${when}.`;
}

function ByHandForm({ order, request, onClose, onDone }: { order: OrderDetail; request: Request; onClose: () => void; onDone: Done }) {
  const id = useId();
  const [courier, setCourier] = useState("");
  const [tracking, setTracking] = useState("");
  const [day, setDay] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const save = useReturnPickup("by-hand");
  const submit = () => {
    setErrors({});
    save.mutate(
      { id: order.id, number: request.number, body: { courier, tracking, pickup_on: day } },
      {
        onSuccess: () => {
          onClose();
          onDone(`The pickup of ${request.number} is saved. The shopper is emailed the courier and tracking number.`);
        },
        onError: (err) => setErrors(errorsOf(err)),
      },
    );
  };
  return (
    <FormModal
      open
      onOpenChange={(v) => !v && onClose()}
      title={`Pickup of ${request.number}, booked by hand`}
      description="For a pickup you booked yourself. The shopper is emailed the courier, the day and the tracking number."
      submitLabel="Save the pickup"
      savingLabel="Saving"
      pending={save.isPending}
      error={errors.form}
      onSubmit={submit}
    >
      <CourierFields courier={courier} tracking={tracking} onCourier={setCourier} onTracking={setTracking} errors={errors} disabled={save.isPending} />
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-d`}>Day the courier comes</Label>
        <DateField id={`${id}-d`} label="Day the courier comes" value={day} onChange={(v) => setDay(v ?? "")} clearable disabled={save.isPending} invalid={!!errors.pickup_on} describedBy={`${id}-dn`} className="h-11 sm:h-9" />
        <FieldNote id={`${id}-dn`} error={errors.pickup_on} hint="Leave it empty when the courier did not say." />
      </div>
    </FormModal>
  );
}

/** The pickup part of a request that is approved or on its way back. */
export function ReturnPickupPart({ order, request, onDone }: { order: OrderDetail; request: Request; onDone: Done }) {
  const { can } = useSession();
  const book = useReturnPickup("book");
  const again = useReturnPickup("again");
  const [byHand, setByHand] = useState(false);
  const [problem, setProblem] = useState("");
  const allowed = can("orders.fulfil");
  const p = request.pickup;
  const waiting = request.state === "approved";
  const failed = !!p?.pickup_error && (waiting || request.state === "pickup_booked");
  if (!waiting && !p) return null;
  const busy = book.isPending || again.isPending;
  const run = (step: typeof book, said: string) => {
    setProblem("");
    step.mutate(
      { id: order.id, number: request.number },
      {
        // A pickup Shiprocket did not book shows under the pickup once the order is read again, so it is not said twice.
        onSuccess: (got) => onDone(got.pickup_error ? `${request.number} is booked with Shiprocket, but the pickup itself was not. Ask for it again on the order.` : said),
        onError: (e) => (e instanceof ApiError && e.code === "PICKUP_FAILED" ? undefined : setProblem(errorsOf(e).form || "That did not go through. Try again.")),
      },
    );
  };
  return (
    <div className="grid gap-2 text-sm">
      {p ? (
        <>
          <p className="text-foreground">{pickupText(p, request.state)}</p>
          {p.tracking ? (
            <p className="text-muted-foreground">
              Tracking number <span className="font-mono text-foreground">{p.tracking}</span>, {p.shiprocket ? `booked with Shiprocket${p.by ? ` by ${p.by}` : ""}` : "booked by hand"}.
            </p>
          ) : null}
          {failed ? (
            <p role="alert" className="text-danger">
              {p.pickup_error}
            </p>
          ) : null}
          {p.busy ? <p className="text-muted-foreground">Someone is booking this pickup now.</p> : null}
        </>
      ) : null}
      {problem ? (
        <p role="alert" className="text-danger">
          {problem}
        </p>
      ) : null}
      {allowed ? (
        <div className="flex flex-wrap gap-2">
          {waiting ? (
            <>
              {order.is_test ? (
                <p className="w-full text-xs text-muted-foreground">A test order never goes to Shiprocket, so type its pickup booked by hand.</p>
              ) : (
                <Button type="button" className={BUTTON} disabled={busy || !!p?.busy} onClick={() => run(book, `The pickup of ${request.number} is booked. The shopper is emailed the day and tracking number.`)}>
                  {book.isPending ? "Booking" : "Book the return pickup"}
                </Button>
              )}
              {p?.shiprocket && p.tracking ? null : (
                <Button type="button" variant="outline" className={BUTTON} disabled={busy || !!p?.busy} onClick={() => setByHand(true)}>
                  Booked by hand
                </Button>
              )}
            </>
          ) : null}
          {failed && !waiting && p?.shiprocket ? (
            <Button type="button" variant="outline" className={BUTTON} disabled={busy} onClick={() => run(again, "Pickup booked. The shopper's page shows the day.")}>
              {again.isPending ? "Asking" : "Ask for the pickup again"}
            </Button>
          ) : null}
        </div>
      ) : waiting || failed ? (
        <p className="text-xs text-muted-foreground">Only owners, admins and operations book a return pickup.</p>
      ) : null}
      {byHand ? <ByHandForm order={order} request={request} onClose={() => setByHand(false)} onDone={onDone} /> : null}
    </div>
  );
}

"use client";

import { useState } from "react";

import { Button } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { formatStamp } from "@/lib/format";

import { useOrderAction } from "../api/hooks";
import type { OrderDetail } from "../api/schemas";
import { type Done, errorsOf } from "./order-parts";

const BUTTON = "h-11 px-4 sm:h-9";

/** The address check before dispatch (5a1), at the top of Delivery: what looks wrong with the address and, for the
 * people who pack, "It is right" (a real address the check could not read, such as a village with no house numbers).
 * Change the address stays the button under the address. Everyone who sees orders sees what needs a look. */
export function AddressCheckNote({ order, onDone }: { order: OrderDetail; onDone: Done }) {
  const { can } = useSession();
  const fine = useOrderAction<Record<string, never>>("address-check/fine");
  const [error, setError] = useState("");
  const c = order.address_check;
  if (!c) return null;
  if (c.fine_at) {
    return <p className="mb-3 text-sm text-muted-foreground">{`The check asked for a look at this address. ${c.fine_by} said it is right, ${formatStamp(c.fine_at)}.`}</p>;
  }
  const markRight = () => {
    setError("");
    fine.mutate({ id: order.id, body: {} }, { onSuccess: () => onDone("Marked right. It no longer needs a look."), onError: (err) => setError(errorsOf(err).form ?? "") });
  };
  return (
    <div className="mb-3 grid gap-2 border-l-2 border-danger pl-3">
      <p className="text-sm font-medium text-foreground">Address needs a look before dispatch</p>
      <ul aria-label="What looks wrong" className="grid gap-1 text-sm text-foreground">
        {c.problems.map((p) => (
          <li key={p}>{p}</li>
        ))}
      </ul>
      {can("orders.fulfil") ? (
        <>
          <p className="text-sm text-muted-foreground">
            {order.status === "paid" ? "Ask the shopper, then change it below, or say it is right." : "Ask the shopper. If it is right, say so here."}
          </p>
          <Button type="button" variant="outline" className={`${BUTTON} justify-self-start`} disabled={fine.isPending} onClick={markRight}>
            {fine.isPending ? "Marking" : "It is right"}
          </Button>
        </>
      ) : (
        <p className="text-sm text-muted-foreground">Only owners, admins and operations put an address right.</p>
      )}
      {error ? (
        <p role="alert" className="text-sm text-danger">
          {error}
        </p>
      ) : null}
    </div>
  );
}

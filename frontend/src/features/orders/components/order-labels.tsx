"use client";

import { Printer, Tag } from "lucide-react";

import { PRESS } from "@/components/shared/press";
import { TitleIcon } from "@/components/shared/title-icon";
import { Button } from "@/components/ui/button";
import { useSession } from "@/features/auth/components/session-provider";
import { errorMessage } from "@/lib/api/client";

import { type LabelSheet, usePieceLabels } from "../api/hooks";
import type { OrderDetail } from "../api/schemas";

/** Paid and on its way to the shopper: the pieces exist (or are being packed), so their boxes need labels. The server
 * refuses every other status with the same list (`labelled` in backend/internal/orders/labels.go): change both together. */
const LABELLED = new Set(["paid", "packed", "shipped", "delivered"]);

const BUTTON = "h-11 gap-2 px-4 sm:h-9";

const SHEETS: { sheet: LabelSheet; label: string; busy: string; variant: "default" | "outline" }[] = [
  { sheet: "a4", label: "Print on A4", busy: "Preparing A4", variant: "default" },
  { sheet: "4x6", label: "Label printer", busy: "Preparing labels", variant: "outline" },
];

/** The box label of every piece in the order (13c-5, Legal Metrology), printed by the people who pack. */
export function LabelsPart({ order }: { order: OrderDetail }) {
  const { can } = useSession();
  const print = usePieceLabels(order.id);
  if (!LABELLED.has(order.status)) return null;

  return (
    <section className="border-b border-border p-4 sm:p-5" aria-labelledby={`labels-${order.id}`}>
      <h3 id={`labels-${order.id}`} className="mb-2 flex items-center gap-2 text-sm font-medium text-foreground">
        <TitleIcon icon={Tag} />
        Piece labels
      </h3>
      {can("orders.fulfil") ? (
        <div className="grid gap-3">
          <p className="text-sm text-muted-foreground">
            One label for each piece&apos;s box, with its barcode, MRP and the details the law asks for.
            {order.is_test ? " A test order's labels are marked as a test." : null}
          </p>
          <div className="flex flex-wrap gap-2">
            {SHEETS.map((s) => {
              const busy = print.isPending && print.variables === s.sheet;
              return (
                <Button key={s.sheet} variant={s.variant} className={`${BUTTON} ${PRESS}`} disabled={print.isPending} onClick={() => print.mutate(s.sheet)}>
                  <Printer aria-hidden className="size-4" />
                  {busy ? s.busy : s.label}
                </Button>
              );
            })}
          </div>
          {print.isError ? (
            <p role="alert" className="text-sm text-danger">
              {errorMessage(print.error)}
            </p>
          ) : null}
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">Only owners, admins and operations print piece labels, as they pack the orders.</p>
      )}
    </section>
  );
}

import Link from "next/link";
import { ShoppingBag } from "lucide-react";

import { TitleIcon } from "@/components/shared/title-icon";
import { TestMark } from "@/features/orders/components/order-parts";
import { returnRowText, statusText } from "@/features/orders/lib/orders";
import { formatDateIst } from "@/lib/format";
import { formatPaise } from "@/lib/money";

import type { PersonOrders } from "../api/schemas";
import { Fact } from "./fact";

const NO_MONEY = "Only owners, admins and finance see money";

/** "1 order" or "3 orders". */
function ordersText(n: number): string {
  return n === 1 ? "1 order" : `${n} orders`;
}

/**
 * What a person bought (S9a-4e): how many real orders they paid for and what they spent (less refunds), then their
 * last ten paid orders, each opening the order. Test orders are listed and marked but never counted. Money only for
 * owners, admins and finance; the server leaves it out for everyone else.
 */
export function OrdersPart({ orders }: { orders: PersonOrders }) {
  return (
    <section aria-labelledby="orders-heading" className="border-b border-border p-4 sm:p-5">
      <h3 id="orders-heading" className="mb-3 flex items-center gap-2 text-sm font-medium text-foreground">
        <TitleIcon icon={ShoppingBag} />
        Orders
      </h3>
      <dl className="grid grid-cols-2 gap-x-4 gap-y-4">
        <Fact label="Paid for" value={ordersText(orders.count)} />
        <Fact label="Spent" value={orders.spent_paise === null ? NO_MONEY : formatPaise(orders.spent_paise)} />
      </dl>
      {orders.recent.length === 0 ? (
        <p className="mt-4 text-sm text-muted-foreground">Has not paid for an order yet.</p>
      ) : (
        <ul aria-label="Orders of this person" className="mt-4">
          {orders.recent.map((o) => (
            <li key={o.id} className="border-b border-border last:border-b-0">
              <Link href={`/orders?open=${encodeURIComponent(o.id)}`} className="flex min-h-11 flex-wrap items-baseline justify-between gap-x-4 gap-y-0.5 py-2.5 transition-colors hover:text-foreground">
                <span className="flex items-center gap-2 text-sm text-foreground">
                  {o.number}
                  {o.test ? <TestMark /> : null}
                  {o.return_state ? <span className={o.return_state === "asked" ? "text-xs text-danger" : "text-xs text-muted-foreground"}>{returnRowText(o.return_state, o.return_exchange)}</span> : null}
                </span>
                <span className="text-xs tabular-nums text-muted-foreground">
                  {[statusText(o.status), formatDateIst(new Date(o.paid_at)), o.total_paise === null ? null : formatPaise(o.total_paise)].filter(Boolean).join(", ")}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

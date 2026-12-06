"use client";

import { Package, Truck } from "lucide-react";
import Link from "next/link";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { FormField } from "@/components/shared/form-field";
import { PxSelect } from "@/components/shared/px-select";

import type { Expense, ExpenseList } from "../api/expenses";

const PARTS = [
  { value: "goods", label: "The goods", icon: Package },
  { value: "extra", label: "Freight and packing", icon: Truck },
] as const;

type Props = {
  expense: Expense | null;
  picks: NonNullable<ExpenseList["purchase_orders"]> | null;
  orderId: string;
  part: string;
  errors: Record<string, string>;
  disabled: boolean;
  onOrder: (id: string) => void;
  onPart: (part: "goods" | "extra") => void;
};

/**
 * The purchase order an expense pays (12b2): the goods (an advance, the balance) or freight and packing, which goes into
 * the order's cost a piece. Only people who see purchase orders choose it; anyone else reads what the expense names.
 */
export function ExpensePurchase({ expense, picks, orderId, part, errors, disabled, onOrder, onPart }: Props) {
  if (picks === null) {
    if (!expense?.purchase_order_number) return null;
    return (
      <p className="text-xs text-muted-foreground">
        Pays {expense.purchase_order_number}, {expense.purchase_part === "extra" ? "freight and packing" : "the goods"}.
      </p>
    );
  }
  const items = [{ value: "", label: "None" }, ...picks.map((p) => ({ value: p.id, label: p.number, description: p.vendor_name }))];
  if (expense?.purchase_order_id && !picks.some((p) => p.id === expense.purchase_order_id)) {
    items.push({ value: expense.purchase_order_id, label: expense.purchase_order_number, description: "Cancelled since" });
  }
  return (
    <div className="grid gap-3">
      <FormField id="exp-po" label="Purchase order it pays" error={errors.purchase_order_id} hint="Freight and packing go into the order's cost a piece.">
        <PxSelect id="exp-po" value={orderId} onChange={onOrder} items={items} disabled={disabled} invalid={Boolean(errors.purchase_order_id)} className="h-11 sm:h-9" />
      </FormField>
      {orderId ? (
        <div className="grid gap-2">
          <p aria-hidden className="text-sm">
            What it pays for
          </p>
          <ChoiceToggle label="What it pays for" options={PARTS} value={part === "extra" ? "extra" : "goods"} onChange={onPart} disabled={disabled} />
          {errors.purchase_part ? <p className="text-xs text-danger">{errors.purchase_part}</p> : null}
          <Link href={`/purchase-orders?po=${encodeURIComponent(orderId)}`} className="w-fit text-xs text-muted-foreground underline underline-offset-4">
            Open the order
          </Link>
        </div>
      ) : null}
    </div>
  );
}

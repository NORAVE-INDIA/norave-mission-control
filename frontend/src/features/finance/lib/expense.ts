import { Banknote, Box, Briefcase, Building2, CircleEllipsis, Coffee, CreditCard, Landmark, Laptop, Megaphone, Package, Plane, Receipt, Smartphone, Store, Truck, type LucideIcon } from "lucide-react";

import type { ChoiceOption } from "@/components/shared/choice-toggle";
import { formatPaise } from "@/lib/money";

import type { SplitMode } from "../api/expenses";

// The categories Mission Control starts with, by name (E10d). One the team adds later gets the plain receipt.
const CATEGORY_ICONS: Record<string, LucideIcon> = {
  "stock purchase": Package,
  packaging: Box,
  shipping: Truck,
  "marketplace fees": Store,
  "software and tools": Laptop,
  marketing: Megaphone,
  "professional fees": Briefcase,
  "government and filings": Landmark,
  travel: Plane,
  office: Building2,
  "food and refreshments": Coffee,
};

/** The icon for an expense category, from its name. */
export function categoryIcon(name: string): LucideIcon {
  return CATEGORY_ICONS[name.trim().toLowerCase()] ?? Receipt;
}

/** 100 percent in basis points. */
export const WHOLE = 10000;

/** How money was paid, picked from cards (2 to 5 choices are cards, not a dropdown). */
export const PAY_MODES: readonly ChoiceOption<string>[] = [
  { value: "upi", label: "UPI", icon: Smartphone },
  { value: "bank", label: "Bank transfer", icon: Landmark },
  { value: "card", label: "Card", icon: CreditCard },
  { value: "cash", label: "Cash", icon: Banknote },
  { value: "other", label: "Other", icon: CircleEllipsis },
];

export function payModeLabel(v: string): string {
  return PAY_MODES.find((m) => m.value === v)?.label ?? v;
}

/**
 * The server's split (internal/finance/split.ByShares), so the preview is what will be saved: each part is its share
 * rounded down, then the odd paise go one each to the largest remainders, between equal ones in the order given.
 * BigInt, since an expense first split by amounts weighs by those amounts and total times weight passes 2^53.
 */
export function byShares(total: number, weights: number[]): number[] | null {
  const sum = weights.reduce((a, w) => a + BigInt(w), BigInt(0));
  if (weights.length === 0 || sum === BigInt(0) || total < 0 || weights.some((w) => w < 0)) return null;
  const t = BigInt(total);
  const out = weights.map((w) => (t * BigInt(w)) / sum);
  const rem = weights.map((w) => (t * BigInt(w)) % sum);
  let given = out.reduce((a, x) => a + x, BigInt(0));
  // Array sort is stable, so equal remainders keep the order given.
  const order = weights.map((_, i) => i).sort((a, b) => (rem[b] > rem[a] ? 1 : rem[b] < rem[a] ? -1 : 0));
  for (let k = 0; given < t; k++) {
    out[order[k % order.length]] += BigInt(1);
    given += BigInt(1);
  }
  return out.map(Number);
}

export type SplitPerson = { id: string; name: string; weight: number };
export type SplitPreview = { amounts: number[] | null; problem: string };

/** Each partner's part as the server will work it out, or the problem in the words the server would use. */
export function splitPreview(total: number, mode: SplitMode, people: SplitPerson[], typed: Record<string, number>): SplitPreview {
  if (people.length === 0) return { amounts: null, problem: "Choose the partners first, on Partners." };
  if (total <= 0) return { amounts: null, problem: "" };
  if (mode === "shares") {
    const out = byShares(total, people.map((p) => p.weight));
    return out ? { amounts: out, problem: "" } : { amounts: null, problem: "The partners' shares cannot split this amount." };
  }
  const values = people.map((p) => typed[p.id] ?? 0);
  const sum = values.reduce((a, v) => a + v, 0);
  if (mode === "amount") {
    return sum === total ? { amounts: values, problem: "" } : { amounts: null, problem: `The amounts add to ${formatPaise(sum)}, not ${formatPaise(total)}.` };
  }
  if (sum !== WHOLE) return { amounts: null, problem: "The percents must add to 100%." };
  return { amounts: byShares(total, values), problem: "" };
}

/** The GST on a bill: CGST, SGST, IGST and cess together. */
export function gstOf(x: { cgst_paise: number; sgst_paise: number; igst_paise: number; cess_paise: number }): number {
  return x.cgst_paise + x.sgst_paise + x.igst_paise + x.cess_paise;
}

// The month helpers live in lib/month (shared with Razorpay payouts); kept here too for the expense screens' imports.
export { monthLabel, shiftMonth, thisMonth } from "@/lib/month";

/**
 * The server's weights for splitting again by shares an expense first split by amounts (expenses.amountWeights): the
 * same proportions in a hundred million parts.
 */
export function amountWeights(amounts: number[]): number[] {
  const sum = amounts.reduce((a, w) => a + BigInt(w), BigInt(0));
  if (sum <= BigInt(0)) return amounts.map(() => 0);
  return amounts.map((a) => Number((BigInt(a) * BigInt(100_000_000)) / sum));
}

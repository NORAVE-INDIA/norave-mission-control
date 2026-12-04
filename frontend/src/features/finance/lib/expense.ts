import { formatPaise } from "@/lib/money";

import type { SplitMode } from "../api/expenses";

/** 100 percent in basis points. */
export const WHOLE = 10000;

export const PAY_MODES = [
  { value: "upi", label: "UPI" },
  { value: "bank", label: "Bank transfer" },
  { value: "card", label: "Card" },
  { value: "cash", label: "Cash" },
  { value: "other", label: "Other" },
] as const;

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

const monthFmt = new Intl.DateTimeFormat("en-IN", { month: "long", year: "numeric", timeZone: "UTC" });

/** "2026-12" as "December 2026". */
export function monthLabel(m: string): string {
  const [y, mo] = m.split("-").map(Number);
  return monthFmt.format(new Date(Date.UTC(y, mo - 1, 15)));
}

/** The month before or after "2026-12". */
export function shiftMonth(m: string, by: number): string {
  const [y, mo] = m.split("-").map(Number);
  const d = new Date(Date.UTC(y, mo - 1 + by, 15));
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}`;
}

/** This month in IST, written 2026-12. */
export function thisMonth(now = new Date()): string {
  const ist = new Date(now.getTime() + 330 * 60_000);
  return `${ist.getUTCFullYear()}-${String(ist.getUTCMonth() + 1).padStart(2, "0")}`;
}

/**
 * The server's weights for splitting again by shares an expense first split by amounts (expenses.amountWeights): the
 * same proportions in a hundred million parts.
 */
export function amountWeights(amounts: number[]): number[] {
  const sum = amounts.reduce((a, w) => a + BigInt(w), BigInt(0));
  if (sum <= BigInt(0)) return amounts.map(() => 0);
  return amounts.map((a) => Number((BigInt(a) * BigInt(100_000_000)) / sum));
}

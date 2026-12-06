import { monthLabel, shiftMonth, thisMonth } from "@/lib/month";

import type { Credit } from "../api/expenses";

/** A credit state in plain words: its name and what it means for this bill (11d). */
export function creditWords(c: Credit): { label: string; hint: string } {
  switch (c.state) {
    case "blocked":
      return c.by_hand
        ? { label: "Blocked", hint: `Blocked by ${c.set_by_name || "hand"}, so its GST is not claimed.` }
        : { label: "Blocked", hint: "Its category does not allow claiming its GST." };
    case "no_gstin":
      return { label: "No GSTIN", hint: "Without the seller's GSTIN there is no credit. Add it to the expense." };
    case "reverse_charge":
      return { label: "Reverse charge", hint: "Claimed after we pay its tax ourselves." };
    case "waiting_bill":
      return { label: "Waiting for the bill", hint: "Add the bill number to the expense when the bill comes." };
    case "waiting":
      return { label: "Waiting", hint: "Not seen in GSTR-2B yet." };
    case "seen":
      return { label: "Seen in GSTR-2B", hint: `In ${monthLabel(c.month)}${c.set_by_name ? `, marked by ${c.set_by_name}` : ""}.` };
    default:
      return { label: "", hint: "" };
  }
}

/** The newest GSTR-2B out: a month's comes out on the 14th of the next month, in IST as the server decides. */
export function latest2B(now = new Date()): string {
  const istDay = new Date(now.getTime() + 330 * 60_000).getUTCDate();
  return shiftMonth(thisMonth(now), istDay >= 14 ? -1 : -2);
}

/**
 * The GSTR-2B months a bill of `day` (2026-10-20) can be seen in: from its own month to the newest one out, newest first,
 * at most two years.
 */
export function seenMonths(day: string, now = new Date()): string[] {
  const first = day.slice(0, 7);
  const out: string[] = [];
  for (let m = latest2B(now); m >= first && out.length < 24; m = shiftMonth(m, -1)) out.push(m);
  return out;
}

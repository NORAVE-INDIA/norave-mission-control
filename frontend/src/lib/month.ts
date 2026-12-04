/** Months written 2026-12, as the money screens keep them in the address. */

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

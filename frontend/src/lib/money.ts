/** Money is whole paise everywhere. These two turn it into Rs text and back. */

const rupees = new Intl.NumberFormat("en-IN", { minimumFractionDigits: 0, maximumFractionDigits: 2 });
const rupeesFixed = new Intl.NumberFormat("en-IN", { minimumFractionDigits: 2, maximumFractionDigits: 2 });

/** 49900 gives "Rs 499", 129950 gives "Rs 1,299.50", 150000 gives "Rs 1,500". */
export function formatPaise(paise: number): string {
  const whole = paise % 100 === 0;
  return `Rs ${(whole ? rupees : rupeesFixed).format(paise / 100)}`;
}

/** "Rs 499 to Rs 899", or one price when both ends match. */
export function formatPaiseRange(min: number, max: number): string {
  return min === max ? formatPaise(min) : `${formatPaise(min)} to ${formatPaise(max)}`;
}

/** The text the person types, "1299.5" or "1,299.50" or "Rs 499", as paise. null when it is not a price. */
export function parseRupees(text: string): number | null {
  const clean = text.trim().replace(/^rs\.?\s*/i, "").replace(/,/g, "");
  if (!/^\d+(\.\d{1,2})?$/.test(clean)) return null;
  const [whole, frac = ""] = clean.split(".");
  return Number(whole) * 100 + Number(frac.padEnd(2, "0"));
}

/** Paise as the plain text for an input box: 129950 gives "1299.50", 49900 gives "499". */
export function paiseToInput(paise: number | null | undefined): string {
  if (paise === null || paise === undefined) return "";
  return paise % 100 === 0 ? String(paise / 100) : (paise / 100).toFixed(2);
}

/** The most a price may be, Rs 10,00,000. */
export const MAX_PRICE_PAISE = 100_000_000;

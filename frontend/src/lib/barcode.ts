/**
 * Barcodes as Mission Control reads them (S17a): EAN-13, its last digit checked. The same rule runs in Go
 * (catalog/barcode_rules.go) and in the database (catalog.ean13_ok); one shared list of numbers keeps the three in step.
 */

export type BarcodeCheck = { code: string; problem: "" } | { code: ""; problem: string };

/** The EAN-13 last digit for the first 12: digits in even places count three times. */
export function checkDigit(first12: string): string {
  let sum = 0;
  for (let i = 0; i < 12; i++) sum += Number(first12[i]) * (i % 2 === 1 ? 3 : 1);
  return String((10 - (sum % 10)) % 10);
}

/** What was typed or scanned, as the 13 digit code it stands for, or the reason it is not one, in the words shown. */
export function readBarcode(input: string): BarcodeCheck {
  let code = input.replace(/[\s-]/g, "");
  if (code === "") return { code: "", problem: "Enter the number under the stripes." };
  if (!/^\d+$/.test(code)) return { code: "", problem: "A barcode has only digits." };
  if (code.length === 12) code = `0${code}`;
  if (code.length !== 13) return { code: "", problem: "A barcode has 13 digits (12 on some American labels)." };
  if (code[12] !== checkDigit(code.slice(0, 12))) return { code: "", problem: "This number has a typo. Check the label again." };
  return { code, problem: "" };
}

/** The digits in groups as printed under the stripes: 1 234567 890123. */
export function groupedBarcode(code: string): string {
  return code.length === 13 ? `${code[0]} ${code.slice(1, 7)} ${code.slice(7)}` : code;
}

export const BARCODE_KIND_LABEL: Record<string, string> = { gs1: "GS1", inhouse: "In-house" };

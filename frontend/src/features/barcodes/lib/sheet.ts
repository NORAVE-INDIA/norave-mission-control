/**
 * A GS1 sheet as people have it (Phase 1): a CSV file, or rows pasted from a spreadsheet (tabs between cells). Two
 * columns, SKU and barcode, in either order; a header row is found by its words and skipped. Barcodes stay text, so a
 * leading 0 is never lost the way a spreadsheet loses it in a number cell.
 */
export type SheetLine = { sku: string; code: string };
export type Sheet = { lines: SheetLine[]; problem: string };

const MAX_LINES = 500;

function cells(row: string, sep: string): string[] {
  if (sep === "\t") return row.split("\t").map((c) => c.trim());
  // CSV: commas (semicolons where a spreadsheet uses them), with quotes around a cell that holds one; "" inside quotes is
  // one quote.
  const out: string[] = [];
  let cur = "";
  let quoted = false;
  for (let i = 0; i < row.length; i++) {
    const ch = row[i];
    if (quoted) {
      if (ch === '"' && row[i + 1] === '"') {
        cur += '"';
        i++;
      } else if (ch === '"') quoted = false;
      else cur += ch;
    } else if (ch === '"') quoted = true;
    else if (ch === sep) {
      out.push(cur.trim());
      cur = "";
    } else cur += ch;
  }
  out.push(cur.trim());
  return out;
}

const digitsOf = (c: string) => c.replace(/[\s-]/g, "");
// A barcode is 12 or 13 digits; a SKU made only of digits is usually shorter, so the longest such cell wins.
const codeAt = (c: string[]) => {
  const scored = c.map((x, i) => ({ i, n: /^[\d\s-]+$/.test(x) ? digitsOf(x).length : 0 })).filter((x) => x.n >= 8);
  scored.sort((a, b) => Number(b.n === 13 || b.n === 12) - Number(a.n === 13 || a.n === 12) || b.n - a.n);
  return scored[0]?.i ?? -1;
};
const CODE_WORD = /\b(barcode|gtin|gtin13|ean|ean13|ean-13|upc|code)\b/;

export function readSheet(text: string): Sheet {
  const rows = text.replace(/^﻿/, "").split(/\r?\n/).filter((r) => r.trim() !== "");
  if (rows.length === 0) return { lines: [], problem: "The sheet is empty." };
  const sep = rows[0].includes("\t") ? "\t" : !rows[0].includes(",") && rows[0].includes(";") ? ";" : ",";
  let skuAt = -1;
  let codeCol = -1;
  const head = cells(rows[0], sep).map((c) => c.toLowerCase());
  const named = head.some((c) => c.includes("sku")) && head.some((c) => CODE_WORD.test(c) && !c.includes("sku"));
  if (named) {
    skuAt = head.findIndex((c) => c.includes("sku"));
    codeCol = head.findIndex((c, i) => i !== skuAt && CODE_WORD.test(c));
  }
  // A first row without any barcode-like number is a header too, even when its words are not ones we know.
  const header = named || (rows.length > 1 && codeAt(cells(rows[0], sep)) < 0);
  const body = header ? rows.slice(1) : rows;
  if (body.length > MAX_LINES) return { lines: [], problem: `A sheet can have up to ${MAX_LINES} lines. Split it in two.` };
  const lines = body.map((row) => {
    const c = cells(row, sep);
    if (named) return { sku: c[skuAt] ?? "", code: c[codeCol] ?? "" };
    // No header: the barcode is the 12 or 13 digit cell, the SKU the other one.
    const at = codeAt(c);
    return at < 0 ? { sku: c[0] ?? "", code: c[1] ?? "" } : { sku: c.find((_, i) => i !== at) ?? "", code: c[at] };
  });
  if (lines.length === 0) return { lines: [], problem: "The sheet has a header but no lines." };
  return { lines, problem: "" };
}

/**
 * A GS1 sheet as people have it (Phase 1): a CSV file, or rows pasted from a spreadsheet (tabs between cells). Two
 * columns, SKU and barcode, in either order; a header row is found by its words and skipped. Barcodes stay text, so a
 * leading 0 is never lost the way a spreadsheet loses it in a number cell.
 */
export type SheetLine = { sku: string; code: string };
export type Sheet = { lines: SheetLine[]; problem: string };

const MAX_LINES = 1000;

function cells(row: string, sep: string): string[] {
  if (sep === "\t") return row.split("\t").map((c) => c.trim());
  // CSV: commas, with quotes around a cell that holds a comma; "" inside quotes is one quote.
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
    else if (ch === ",") {
      out.push(cur.trim());
      cur = "";
    } else cur += ch;
  }
  out.push(cur.trim());
  return out;
}

const isCode = (c: string) => /^[\d\s-]{8,}$/.test(c);

export function readSheet(text: string): Sheet {
  const rows = text.replace(/^﻿/, "").split(/\r?\n/).filter((r) => r.trim() !== "");
  if (rows.length === 0) return { lines: [], problem: "The sheet is empty." };
  const sep = rows[0].includes("\t") ? "\t" : ",";
  let skuAt = -1;
  let codeAt = -1;
  const head = cells(rows[0], sep).map((c) => c.toLowerCase());
  const named = head.some((c) => c.includes("sku")) && head.some((c) => /barcode|gtin|ean|code/.test(c) && !c.includes("sku"));
  if (named) {
    skuAt = head.findIndex((c) => c.includes("sku"));
    codeAt = head.findIndex((c, i) => i !== skuAt && /barcode|gtin|ean|code/.test(c));
  }
  const body = named ? rows.slice(1) : rows;
  if (body.length > MAX_LINES) return { lines: [], problem: `A sheet can have up to ${MAX_LINES} lines. Split it in two.` };
  const lines = body.map((row) => {
    const c = cells(row, sep);
    if (named) return { sku: c[skuAt] ?? "", code: c[codeAt] ?? "" };
    // No header: the barcode is the cell made of digits, the SKU the other one.
    const at = c.findIndex(isCode);
    return at < 0 ? { sku: c[0] ?? "", code: c[1] ?? "" } : { sku: c.find((_, i) => i !== at) ?? "", code: c[at] };
  });
  if (lines.length === 0) return { lines: [], problem: "The sheet has a header but no lines." };
  return { lines, problem: "" };
}

import type { Side } from "@/components/shared/side-tabs";
import { addTags, type TagRules } from "@/lib/tags";

import type { ChartKind, SizeChartInput } from "../api/size-charts";

/** The server's limits (backend/internal/catalog/size_charts.go). */
export const CHART_LIMITS = { name: 60, columns: 12, rows: 30, cell: 40, note: 400 } as const;

/** The kinds of chart. A shopper keeps one size per kind, and the store draws each kind's measuring figure. */
export const KIND_OPTIONS: readonly { value: ChartKind; label: string; description?: string }[] = [
  { value: "hats", label: "Hats" },
  { value: "caps", label: "Caps" },
  { value: "boots", label: "Boots and shoes" },
  { value: "belts", label: "Belts" },
  { value: "full_sleeve", label: "Full sleeve", description: "Jackets and shirts" },
  { value: "half_sleeve", label: "Half sleeve", description: "Jackets, shirts and t-shirts" },
  { value: "vests", label: "Vests", description: "Sleeveless" },
  { value: "lowers", label: "Lowers", description: "Jeans and trousers" },
  { value: "other", label: "Other" },
];

export type ChartDraft = Omit<SizeChartInput, "version">;

/**
 * Starting tables with the usual measurements, to edit before linking: a maker's own chart may differ. Nothing shows on
 * the store until a product links the chart.
 */
export const STARTING_CHARTS: Record<Exclude<ChartKind, "other">, ChartDraft> = {
  hats: {
    name: "Hats by head size",
    kind: "hats",
    columns: ["Hat size", "Head (cm)", "Head (in)"],
    rows: [
      ["6 3/4", "54", "21 1/4"],
      ["6 7/8", "55", "21 5/8"],
      ["7", "56", "22"],
      ["7 1/8", "57", "22 3/8"],
      ["7 1/4", "58", "22 3/4"],
      ["7 3/8", "59", "23 1/8"],
      ["7 1/2", "60", "23 1/2"],
      ["7 5/8", "61", "23 7/8"],
      ["7 3/4", "62", "24 1/4"],
    ],
    note: "Measure around your head with a soft tape, just above the ears and across the forehead. Between two sizes, take the larger.",
  },
  boots: {
    name: "Boots by UK size",
    kind: "boots",
    columns: ["UK", "EU", "Foot length (cm)"],
    rows: [
      ["6", "39", "24.5"],
      ["7", "40.5", "25.4"],
      ["8", "42", "26.2"],
      ["9", "43", "27.1"],
      ["10", "44.5", "27.9"],
      ["11", "45.5", "28.8"],
      ["12", "47", "29.6"],
    ],
    note: "Stand on paper and measure from the heel to the longest toe, late in the day when feet are largest.",
  },
  belts: {
    name: "Belts by waist",
    kind: "belts",
    columns: ["Belt size", "Waist (in)", "Waist (cm)"],
    rows: [
      ["32", "30", "76"],
      ["34", "32", "81"],
      ["36", "34", "86"],
      ["38", "36", "91"],
      ["40", "38", "97"],
      ["42", "40", "102"],
      ["44", "42", "107"],
    ],
    note: "Choose a belt two inches above your trouser waist, or measure where the belt sits.",
  },
  caps: {
    name: "Caps by head size",
    kind: "caps",
    columns: ["Size", "Head (cm)", "Head (in)"],
    rows: [
      ["S/M", "55-57", "21 3/4-22 1/2"],
      ["L/XL", "58-60", "22 3/4-23 1/2"],
    ],
    note: "Measure around your head, just above the ears and across the forehead.",
  },
  full_sleeve: {
    name: "Jackets and full sleeve shirts",
    kind: "full_sleeve",
    columns: ["Size", "Chest (in)", "Shoulder (in)", "Sleeve (in)", "Length (in)"],
    rows: [
      ["S", "38", "17", "24 1/2", "28"],
      ["M", "40", "17 1/2", "25", "29"],
      ["L", "42", "18 1/4", "25 1/2", "30"],
      ["XL", "44", "19", "26", "31"],
      ["XXL", "46", "19 3/4", "26 1/2", "32"],
    ],
    note: "Chest: around the fullest part, under the arms. Sleeve: from the shoulder seam to the wrist bone.",
  },
  half_sleeve: {
    name: "Half sleeve jackets and shirts",
    kind: "half_sleeve",
    columns: ["Size", "Chest (in)", "Shoulder (in)", "Sleeve (in)", "Length (in)"],
    rows: [
      ["S", "38", "17", "8", "27"],
      ["M", "40", "17 1/2", "8 1/2", "28"],
      ["L", "42", "18 1/4", "9", "29"],
      ["XL", "44", "19", "9 1/2", "30"],
      ["XXL", "46", "19 3/4", "10", "31"],
    ],
    note: "Chest: around the fullest part, under the arms. Length: from the top of the shoulder to the hem.",
  },
  vests: {
    name: "Vests",
    kind: "vests",
    columns: ["Size", "Chest (in)", "Length (in)"],
    rows: [
      ["S", "38", "25"],
      ["M", "40", "26"],
      ["L", "42", "27"],
      ["XL", "44", "28"],
    ],
    note: "Chest: around the fullest part, under the arms, over a shirt.",
  },
  lowers: {
    name: "Jeans and trousers",
    kind: "lowers",
    columns: ["Size", "Waist (in)", "Hip (in)", "Inseam (in)", "Length (in)"],
    rows: [
      ["30", "30", "38", "31", "40"],
      ["32", "32", "40", "31 1/2", "41"],
      ["34", "34", "42", "32", "41 1/2"],
      ["36", "36", "44", "32", "42"],
      ["38", "38", "46", "32 1/2", "42 1/2"],
    ],
    note: "Waist: where the waistband sits. Inseam: from the crotch to the ankle, along the inner leg.",
  },
};

/**
 * The women's own starting tables, for the kinds whose sizes differ. UK sizes are one scale, so hers is the lower half of
 * his with the same feet: https://www.asos.com/discover/size-charts/women/shoes. Belts are two inches above the trouser
 * waist for both: https://www.hugoboss.com/us/size-charts/womenswear-belts/size-chart_BOSS_w4.html. Hats go by the head.
 */
export const WOMENS_STARTING_CHARTS: Record<"boots" | "belts", ChartDraft> = {
  boots: {
    ...STARTING_CHARTS.boots,
    name: "Women's boots by UK size",
    rows: [
      ["3", "36", "22"],
      ["4", "37", "22.9"],
      ["5", "38", "23.7"],
      ["6", "39", "24.5"],
      ["7", "40.5", "25.4"],
      ["8", "42", "26.2"],
    ],
  },
  belts: {
    ...STARTING_CHARTS.belts,
    name: "Women's belts by waist",
    rows: [
      ["28", "26", "66"],
      ["30", "28", "71"],
      ["32", "30", "76"],
      ["34", "32", "81"],
      ["36", "34", "86"],
      ["38", "36", "91"],
    ],
  },
};

export const BLANK_CHART: ChartDraft = { name: "", kind: "other", columns: ["Size", ""], rows: [["", ""]], note: "" };

/** The tables a new chart starts from, the usual measurements first and a blank one last. */
export const CHART_STARTS: readonly { label: string; draft: ChartDraft; /** Whose sizes they are, when the other side has its own table. */ side?: Side }[] = [
  ...Object.values(STARTING_CHARTS).map((draft) => ({ label: draft.name, draft, side: draft.kind in WOMENS_STARTING_CHARTS ? ("men" as const) : undefined })),
  ...Object.values(WOMENS_STARTING_CHARTS).map((draft) => ({ label: draft.name, draft, side: "women" as const })),
  { label: "A blank chart", draft: BLANK_CHART },
];

export function addColumn(d: ChartDraft): ChartDraft {
  if (d.columns.length >= CHART_LIMITS.columns) return d;
  return { ...d, columns: [...d.columns, ""], rows: d.rows.map((r) => [...r, ""]) };
}

export function removeColumn(d: ChartDraft, at: number): ChartDraft {
  if (d.columns.length <= 1) return d;
  return { ...d, columns: d.columns.filter((_, i) => i !== at), rows: d.rows.map((r) => r.filter((_, i) => i !== at)) };
}

export function addRow(d: ChartDraft): ChartDraft {
  if (d.rows.length >= CHART_LIMITS.rows) return d;
  return { ...d, rows: [...d.rows, d.columns.map(() => "")] };
}

export function removeRow(d: ChartDraft, at: number): ChartDraft {
  return { ...d, rows: d.rows.filter((_, i) => i !== at) };
}

export function setColumn(d: ChartDraft, at: number, v: string): ChartDraft {
  return { ...d, columns: d.columns.map((c, i) => (i === at ? v : c)) };
}

export function setCell(d: ChartDraft, row: number, col: number, v: string): ChartDraft {
  return { ...d, rows: d.rows.map((r, i) => (i === row ? r.map((c, j) => (j === col ? v : c)) : r)) };
}

/** "7 1/8" as 7.125, or null for a size in letters. */
function sizeNumber(size: string): number | null {
  const m = /^(\d+(?:\.\d+)?)(?: (\d+)\/(\d+))?$/.exec(size.trim());
  return m ? Number(m[1]) + (m[2] ? Number(m[2]) / Number(m[3]) : 0) : null;
}

/** The sizes with a chart's own (its first column) added, smallest first when they are all numbers. */
export function withChartSizes(sizes: readonly string[], chart: Pick<ChartDraft, "rows">, rules: TagRules) {
  const added = addTags(sizes, chart.rows.map((r) => r[0] ?? "").join("\n"), rules);
  if (added.values.every((v) => sizeNumber(v) !== null)) added.values.sort((a, b) => (sizeNumber(a) ?? 0) - (sizeNumber(b) ?? 0));
  return added;
}

export const sameChart = (a: ChartDraft, b: ChartDraft) => JSON.stringify(a) === JSON.stringify(b);

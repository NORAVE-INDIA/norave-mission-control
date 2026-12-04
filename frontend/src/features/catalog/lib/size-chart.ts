import type { ChartKind, SizeChartInput } from "../api/size-charts";

/** The server's limits (backend/internal/catalog/size_charts.go). */
export const CHART_LIMITS = { name: 60, columns: 12, rows: 30, cell: 40, note: 400 } as const;

export const KIND_OPTIONS: readonly { value: ChartKind; label: string }[] = [
  { value: "hats", label: "Hats" },
  { value: "boots", label: "Boots" },
  { value: "belts", label: "Belts" },
  { value: "other", label: "Other" },
];

export type ChartDraft = Omit<SizeChartInput, "version">;

/**
 * Starting tables with the usual measurements, to edit before linking: a maker's own chart may differ. Nothing shows on
 * the store until a product links the chart.
 */
export const STARTING_CHARTS: Record<"hats" | "boots" | "belts", ChartDraft> = {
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
    note: "Choose two sizes above your trouser waist, or measure where the belt sits.",
  },
};

export const BLANK_CHART: ChartDraft = { name: "", kind: "other", columns: ["Size", ""], rows: [["", ""]], note: "" };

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

export const sameChart = (a: ChartDraft, b: ChartDraft) => JSON.stringify(a) === JSON.stringify(b);

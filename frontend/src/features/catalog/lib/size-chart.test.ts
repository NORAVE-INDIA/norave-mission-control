import { describe, expect, it } from "vitest";

import { addColumn, addRow, BLANK_CHART, CHART_LIMITS, removeColumn, removeRow, setCell, STARTING_CHARTS, withChartSizes, WOMENS_STARTING_CHARTS } from "./size-chart";

describe("size chart editing", () => {
  it("adds and removes a column in every row", () => {
    const d = addColumn(STARTING_CHARTS.hats);
    expect(d.columns).toHaveLength(4);
    expect(d.rows.every((r) => r.length === 4)).toBe(true);
    const back = removeColumn(d, 3);
    expect(back.columns).toEqual(STARTING_CHARTS.hats.columns);
    expect(back.rows).toEqual(STARTING_CHARTS.hats.rows);
  });

  it("keeps at least one column and stops at the limits", () => {
    expect(removeColumn({ ...BLANK_CHART, columns: ["Size"], rows: [["7"]] }, 0).columns).toEqual(["Size"]);
    let d = BLANK_CHART;
    for (let i = 0; i < 20; i++) d = addColumn(d);
    expect(d.columns).toHaveLength(CHART_LIMITS.columns);
    for (let i = 0; i < 40; i++) d = addRow(d);
    expect(d.rows).toHaveLength(CHART_LIMITS.rows);
  });

  it("changes one cell and removes one row", () => {
    const d = setCell(STARTING_CHARTS.boots, 1, 2, "25.5");
    expect(d.rows[1]).toEqual(["7", "40.5", "25.5"]);
    expect(STARTING_CHARTS.boots.rows[1][2]).toBe("25.4");
    expect(removeRow(d, 0).rows[0][0]).toBe("7");
  });

  it("starting tables fit the limits and every row matches its columns", () => {
    for (const c of [...Object.values(STARTING_CHARTS), ...Object.values(WOMENS_STARTING_CHARTS)]) {
      expect(c.rows.every((r) => r.length === c.columns.length)).toBe(true);
      expect(c.note.length).toBeLessThanOrEqual(CHART_LIMITS.note);
      expect(c.note).not.toMatch(/—|--/);
    }
  });
});

describe("sizes from a chart", () => {
  const rules = { max: 12, maxLength: 30 };
  it("a piece for everyone takes his sizes and then hers, each once and smallest first", () => {
    const his = withChartSizes([], STARTING_CHARTS.boots, rules).values;
    expect(withChartSizes(his, WOMENS_STARTING_CHARTS.boots, rules).values).toEqual(["3", "4", "5", "6", "7", "8", "9", "10", "11", "12"]);
  });

  it("orders hat sizes by their fraction, keeps letters as the chart has them, and says what did not fit", () => {
    expect(withChartSizes(["7 1/2"], STARTING_CHARTS.hats, rules).values.slice(0, 4)).toEqual(["6 3/4", "6 7/8", "7", "7 1/8"]);
    expect(withChartSizes([], STARTING_CHARTS.vests, rules).values).toEqual(["S", "M", "L", "XL"]);
    expect(withChartSizes([], STARTING_CHARTS.belts, { ...rules, max: 5 }).overLimit).toEqual(["42", "44"]);
  });
});

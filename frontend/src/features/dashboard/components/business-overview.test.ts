import { describe, expect, it } from "vitest";

import { overviewDays } from "./business-overview";

describe("the dashboard's days", () => {
  const now = new Date(2026, 11, 7, 10, 0); // 7 Dec 2026

  it("covers today, the last days with today in, this month and last month", () => {
    expect(overviewDays("today", now)).toEqual({ from: "2026-12-07", to: "2026-12-07" });
    expect(overviewDays("7", now)).toEqual({ from: "2026-12-01", to: "2026-12-07" });
    expect(overviewDays("30", now)).toEqual({ from: "2026-11-08", to: "2026-12-07" });
    expect(overviewDays("month", now)).toEqual({ from: "2026-12-01", to: "2026-12-07" });
    expect(overviewDays("last_month", now)).toEqual({ from: "2026-11-01", to: "2026-11-30" });
  });
});

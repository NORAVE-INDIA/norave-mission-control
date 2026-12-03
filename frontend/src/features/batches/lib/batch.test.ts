import { describe, expect, it } from "vitest";

import { arrivalUntouched, clockText, countOf, dayLabel, istDay, reservedText, scanArrival, sizeLabel, stateLabel } from "./batch";

describe("batch words", () => {
  it("names states and days", () => {
    expect(stateLabel("being_made")).toBe("Being made");
    expect(dayLabel("2027-01-05")).toBe("5 Jan 2027");
    expect(dayLabel("soon")).toBe("soon");
  });
  it("says the dispatch clock", () => {
    expect(clockText(12, "open")).toBe("12 days left");
    expect(clockText(1, "being_made")).toBe("1 day left");
    expect(clockText(0, "ready")).toBe("Due today");
    expect(clockText(-2, "ready")).toBe("2 days late");
    expect(clockText(-2, "dispatched")).toBe("Dispatched");
    expect(clockText(5, "called_off")).toBe("Called off");
  });
  it("says counts and sizes", () => {
    expect(reservedText(12, 30)).toBe("12 of 30 reserved");
    expect(sizeLabel("M", "")).toBe("M");
    expect(sizeLabel("", "")).toBe("One size");
    expect(sizeLabel("8", "Tan")).toBe("8, Tan");
  });
  it("gives the IST day, late in the UTC evening too", () => {
    expect(istDay(0, new Date("2026-11-16T20:00:00Z"))).toBe("2026-11-17");
    expect(istDay(14, new Date("2026-11-16T10:00:00Z"))).toBe("2026-11-30");
  });
});

describe("count arrival by scanning", () => {
  it("starts from 0 while the form holds the reserved numbers, and adds to numbers a person typed", () => {
    expect(scanArrival(["2", "0"], [2, 0], 0)).toEqual([1, 0]);
    expect(scanArrival(["12", "8"], [2, 0], 1)).toEqual([12, 9]);
    expect(arrivalUntouched(["2", "0"], [2, 0])).toBe(true);
    expect(arrivalUntouched(["", "0"], [0, 0])).toBe(false);
  });

  it("reads a box that is not a number as 0, and never takes a count below 0", () => {
    expect(countOf("5a")).toBe(0);
    expect(countOf(" 7 ")).toBe(7);
    expect(scanArrival(["5a", "3"], [2, 0], 0)).toEqual([1, 3]);
    expect(scanArrival(["0", "3"], [2, 0], 0, -1)).toEqual([0, 3]);
  });
});

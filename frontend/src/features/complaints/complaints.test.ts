import { describe, expect, it } from "vitest";

import { clockText, ticketStateText } from "./api/schemas";
import { complaintsHint } from "./components/complaints-tile";
import { complaintsQuery } from "./components/complaints-view";

describe("Complaints", () => {
  it("names the clock and the state in plain words", () => {
    expect(clockText({ days: 3, clock: "green" })).toBe("Day 3");
    expect(clockText({ days: 22, clock: "amber" })).toBe("Day 22, past three weeks");
    expect(clockText({ days: 29, clock: "red" })).toBe("Day 29, past four weeks");
    expect(clockText({ days: 5, clock: "closed" })).toBe("Closed on day 5");
    expect(ticketStateText({ state: "open", waiting: true })).toBe("Waiting for us");
    expect(ticketStateText({ state: "answered", waiting: false })).toBe("Answered");
    expect(ticketStateText({ state: "closed", waiting: false })).toBe("Closed");
  });

  it("asks the server for open, closed or all", () => {
    expect(complaintsQuery("open", 1, 20)).toBe("page=1&size=20&state=open");
    expect(complaintsQuery("", 2, 50)).toBe("page=2&size=50");
    expect(complaintsQuery("lost", 1, 20)).toBe("page=1&size=20");
  });

  it("says on the dashboard how many are late on the month's clock", () => {
    expect(complaintsHint({ open: 0, amber: 0, red: 0, closed: 4 })).toBe("Nothing waiting");
    expect(complaintsHint({ open: 3, amber: 2, red: 1, closed: 0 })).toBe("1 past four weeks");
    expect(complaintsHint({ open: 3, amber: 2, red: 0, closed: 0 })).toBe("2 past three weeks");
    expect(complaintsHint({ open: 3, amber: 0, red: 0, closed: 0 })).toBe("All within three weeks");
  });
});

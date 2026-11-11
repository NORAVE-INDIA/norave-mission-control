import { describe, expect, it } from "vitest";

import { formatDate, formatTime, formatUptime } from "./format";

describe("format", () => {
  it("uses 12 hour time with uppercase AM and PM", () => {
    expect(formatTime(new Date(2026, 10, 12, 15, 4, 5))).toMatch(/^3:04:05 PM$/);
    expect(formatTime(new Date(2026, 10, 12, 0, 1, 0))).toMatch(/^12:01:00 AM$/);
  });
  it("writes dates like 12 Nov 2026", () => {
    expect(formatDate(new Date(2026, 10, 12))).toBe("12 Nov 2026");
  });
  it("reads uptime in plain words", () => {
    expect(formatUptime(1)).toBe("1 second");
    expect(formatUptime(45)).toBe("45 seconds");
    expect(formatUptime(125)).toBe("2 minutes");
    expect(formatUptime(3 * 3600 + 5 * 60)).toBe("3 hours 5 minutes");
    expect(formatUptime(2 * 86400 + 4 * 3600)).toBe("2 days 4 hours");
  });
});

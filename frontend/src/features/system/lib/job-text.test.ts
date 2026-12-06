import { describe, expect, it, vi } from "vitest";

import type { JobRow, JobsReport } from "../api/jobs";
import { jobsInOrder, lastRunText, nextText, schedulerText, tookText } from "./job-text";

const job = (over: Partial<JobRow>): JobRow => ({
  name: "recurring_costs", title: "Add recurring costs", every: "tick", last_at: "2026-12-06T08:44:00Z", last_ms: 420,
  last_outcome: "done", last_reason: "", failed_day: 0, next_at: null, ...over,
});

const report = (over: Partial<JobsReport>): JobsReport => ({ jobs: [], scheduled: true, last_tick_at: "2026-12-06T08:44:00Z", stopped_since: null, ...over });

describe("job text", () => {
  it("says how long in plain words", () => {
    expect(tookText(420)).toBe("under a second");
    expect(tookText(12_400)).toBe("12 seconds");
    expect(tookText(125_000)).toBe("2 minutes");
  });

  it("says how the last run went, with no codes", () => {
    expect(lastRunText(job({}))).toBe("Done 6 Dec 2026, 2:14 PM, took under a second");
    expect(lastRunText(job({ last_outcome: "failed" }))).toBe("Did not finish, 6 Dec 2026, 2:14 PM");
    expect(lastRunText(job({ last_outcome: "skipped" }))).toContain("not set up");
    expect(lastRunText(job({ last_at: null, last_outcome: "" }))).toBe("Not run here yet");
  });

  it("says when the scheduler stopped, and that jobs run by hand where there is none", () => {
    expect(schedulerText(report({ stopped_since: "2026-12-06T08:00:00Z" }))).toEqual({ text: "The scheduler has not run since 6 Dec 2026, 1:30 PM.", bad: true });
    expect(schedulerText(report({})).bad).toBe(false);
    expect(schedulerText(report({ scheduled: false })).text).toContain("started by hand");
    expect(schedulerText(report({ last_tick_at: null })).text).toBe("The scheduler has not run yet.");
  });

  it("puts the jobs that need a look first, the rest in run order", () => {
    const list = [job({ name: "a" }), job({ name: "b", last_outcome: "failed" }), job({ name: "c" }), job({ name: "d", failed_day: 2 })];
    expect(jobsInOrder(list).map((j) => j.name)).toEqual(["b", "d", "a", "c"]);
  });

  it("gives the day for a daily job's next run, the time alone for a half hourly one, nothing once it is past", () => {
    vi.useFakeTimers({ now: new Date("2026-12-06T09:00:00Z") });
    expect(nextText(job({ next_at: "2026-12-06T09:14:00Z" }))).toBe("next about 2:44 PM");
    expect(nextText(job({ every: "day", next_at: "2026-12-06T21:30:00Z" }))).toBe("next about 7 Dec 2026, 3:00 AM");
    expect(nextText(job({ next_at: null }))).toBe("");
    expect(nextText(job({ next_at: "2026-12-06T08:44:00Z" }))).toBe("");
    vi.useRealTimers();
  });
});

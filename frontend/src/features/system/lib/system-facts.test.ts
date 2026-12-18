import { describe, expect, it } from "vitest";

import type { JobsReport } from "../api/jobs";
import type { SystemStatus } from "../api/schemas";
import type { ServicesReport } from "../api/services";
import { systemFacts } from "./system-facts";

const status: SystemStatus = { service: "api", version: "1", env: "development", go_version: "go1", started_at: "2026-12-18T04:00:00Z", uptime_s: 60, database: "ok", database_ms: 4 };
const services: ServicesReport = { can_fix: true, services: [{ key: "email", name: "Email", state: "problem", what: "tested_failed", at: "2026-12-06T08:44:00Z", count: 0 }] };
const jobs: JobsReport = {
  scheduled: false,
  jobs: [
    { name: "payouts", title: "Reading payouts", every: "day", last_at: "2026-12-06T08:44:00Z", last_ms: 10, last_outcome: "failed", last_reason: "dial tcp 10.0.0.1: refused", failed_day: 2 },
    { name: "uploads", title: "Clear unfinished uploads", every: "tick", last_at: "2026-12-06T08:44:00Z", last_ms: 10, last_outcome: "done", last_reason: "", failed_day: 0 },
    { name: "bills", title: "Clear bills never saved", every: "tick", last_at: null, last_ms: 0, last_outcome: "", last_reason: "", failed_day: 0 },
  ],
};
const outbox = { pending: 1, dead: 2, needs_attention: true };

describe("system facts", () => {
  it("waits until every check has answered or failed", () => {
    expect(systemFacts({ data: status, failed: false }, { failed: false }, { data: jobs, failed: false }, { data: outbox, failed: false })).toBe("");
  });

  it("says each check in the cards' own words, and never a job's raw reason", () => {
    const facts = systemFacts({ data: status, failed: false }, { data: services, failed: false }, { data: jobs, failed: false }, { data: outbox, failed: false });
    expect(facts.split("\n")).toEqual([
      "Server: answering. Database: Connected.",
      "Email: Needs a look. The last test failed, 6 Dec 2026, 2:14 PM.",
      "Scheduled jobs: Here jobs run only when started by hand. On the live sites a scheduler starts them every 30 minutes.",
      "Reading payouts: Did not finish, 6 Dec 2026, 2:14 PM. Did not finish 2 times in the last day.",
      "The other 2 jobs have no problem.",
      "Store updates: 1 waiting, 2 stopped trying, needs a look.",
    ]);
    expect(facts).not.toContain("10.0.0.1");
    expect(facts).not.toContain("Clear unfinished uploads");
  });

  it("says a check that failed could not be checked, never that it is fine", () => {
    const facts = systemFacts({ failed: true }, { failed: true }, { failed: true }, { failed: true });
    expect(facts).toBe(
      ["Server: could not be checked.", "Outside services: could not be checked.", "Scheduled jobs: could not be checked.", "Store updates: could not be checked."].join("\n"),
    );
  });
});

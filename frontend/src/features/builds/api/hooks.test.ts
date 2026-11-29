import { describe, expect, it } from "vitest";

import { changedRuns } from "./hooks";
import type { Overview, Run } from "./schemas";

const run = (id: number, status: string, updatedAt: string): Run => ({
  repo: "mc", id, workflow: "CI", title: "t", branch: "stage", sha: "abc1234", event: "push", actor: null,
  status, conclusion: status === "completed" ? "success" : null, startedAt: "2026-11-30T10:00:00Z", updatedAt, url: "",
});
const snap = (...runs: Run[]): Overview => ({ runner: null, runs });

describe("changedRuns", () => {
  it("refreshes running runs and ones that finished since, never the untouched finished ones", () => {
    const before = snap(run(1, "in_progress", "a"), run(2, "completed", "b"), run(3, "in_progress", "c"));
    const after = snap(run(1, "in_progress", "a2"), run(2, "completed", "b"), run(3, "completed", "c2"), run(4, "queued", "d"));
    expect([...changedRuns(before, after)].sort()).toEqual(["mc-1", "mc-3", "mc-4"]);
  });
  it("treats every run as new on the first snapshot", () => {
    expect(changedRuns(undefined, snap(run(2, "completed", "b"))).size).toBe(1);
  });
});

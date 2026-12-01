import { describe, expect, it } from "vitest";

import type { Snapshot } from "./hub";
import { isNetworkFailure, newlyFailed } from "./resume";

type Run = Snapshot["runs"][number];
type Job = Snapshot["jobs"][string][number];

const run = (status: string, conclusion: string | null = null): Run => ({
  repo: "store", id: 9, workflow: "CI and staging deploy", title: "t", branch: "main", sha: "abc1234",
  event: "push", actor: null, status, conclusion, startedAt: "2026-11-30T05:00:00Z", updatedAt: "2026-11-30T05:08:00Z", url: "", attempt: 1,
});
const job = (id: number, conclusion: string | null, status = "completed"): Job => ({ id, name: `j${id}`, status, conclusion, runner: null, startedAt: null, completedAt: null, url: "", steps: [] });
const snap = (r: Run, jobs: Job[]): Snapshot => ({ runner: null, runs: [r], jobs: { "store-9": jobs } });

describe("resuming builds after the internet dropped", () => {
  it("knows a network failure from GitHub's own notes", () => {
    expect(isNetworkFailure(["The self-hosted runner: norave-mac lost communication with the server. Verify the machine is running and has a healthy network connection."])).toBe(true);
    expect(isNetworkFailure(["buildx failed with: ERROR: failed to push: dial tcp: lookup europe-docker.pkg.dev: no such host"])).toBe(true);
    expect(isNetworkFailure(["Get \"https://proxy.golang.org/...\": dial tcp: i/o timeout"])).toBe(true);
    expect(isNetworkFailure(["Could not reach GitHub to read the staging result. Re-run this build once the internet is back."])).toBe(true);
    expect(isNetworkFailure(["Staging failed for this code (https://github.com/x), so production was not deployed."])).toBe(false);
  });

  it("never treats a real failure as a network one", () => {
    expect(isNetworkFailure(["Process completed with exit code 1."])).toBe(false);
    expect(isNetworkFailure(["FAIL src/lib/api/client.test.ts > answers 401"])).toBe(false);
    expect(isNetworkFailure([])).toBe(false);
  });

  it("finds builds that just finished failed, with their failed jobs", () => {
    const going = snap(run("in_progress"), [job(1, "success"), job(2, null, "in_progress")]);
    const failed = snap(run("completed", "failure"), [job(1, "success"), job(2, "failure")]);
    expect(newlyFailed(going, failed).map((f) => [f.run.id, f.jobs])).toEqual([[9, [2]]]);
    expect(newlyFailed(undefined, failed)).toEqual([]); // nothing from before the server started
    expect(newlyFailed(failed, failed)).toEqual([]); // already finished last time
    expect(newlyFailed(going, snap(run("completed", "success"), [job(1, "success"), job(2, "success")]))).toEqual([]);
  });
});

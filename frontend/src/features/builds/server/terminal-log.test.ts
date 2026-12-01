import { describe, expect, it } from "vitest";

import type { Snapshot } from "./hub";
import { buildEvents, drawEvent } from "./terminal-log";

type Run = Snapshot["runs"][number];
type Job = Snapshot["jobs"][string][number];

const run = (status: string, conclusion: string | null = null): Run => ({
  repo: "mc", id: 7, workflow: "CI and staging deploy", title: "CHORE: Release to production", branch: "main", sha: "9d6bd09",
  event: "push", actor: null, status, conclusion, startedAt: "2026-11-30T05:00:00Z", updatedAt: "2026-11-30T05:08:00Z", url: "", attempt: 1,
});
const job = (name: string, status: string, conclusion: string | null = null): Job => ({
  id: [...name].reduce((n, c) => n * 31 + c.charCodeAt(0), 7), name, status, conclusion, runner: "norave-mac-2", startedAt: "2026-11-30T05:00:00Z", completedAt: status === "completed" ? "2026-11-30T05:01:30Z" : null, url: "", steps: [],
});
const snap = (runs: Run[], jobs: Job[] = []): Snapshot => ({ runner: null, runs, jobs: runs.length ? { "mc-7": jobs } : {} });
// Colour codes are for the terminal; tests read the words.
const plain = (s: string) => s.replace(new RegExp(String.raw`\u001b\[[0-9;]*m`, "g"), "");

describe("terminal build log", () => {
  it("prints nothing for the first update, which is only the starting point", () => {
    expect(buildEvents(undefined, snap([run("in_progress")]))).toEqual([]);
  });

  it("follows a build from start to finish, job by job", () => {
    const a = snap([]);
    const b = snap([run("queued")], [job("changes", "queued")]);
    const c = snap([run("in_progress")], [job("changes", "in_progress")]);
    const d = snap([run("in_progress")], [job("changes", "completed", "success"), job("backend", "completed", "failure")]);
    const e = snap([run("completed", "failure")], [job("changes", "completed", "success"), job("backend", "completed", "failure")]);
    const kinds = [buildEvents(a, b), buildEvents(b, c), buildEvents(c, d), buildEvents(d, e)].map((es) => es.map((x) => (x.kind === "job" ? `${x.job.name}:${x.state}` : `${x.kind}`)));
    expect(kinds).toEqual([["run-start"], ["changes:running"], ["changes:success", "backend:failure"], ["run-end"]]);
  });

  it("draws each event as one graph line", () => {
    const done = run("completed", "success");
    expect(plain(drawEvent({ kind: "run-start", run: run("queued") }))).toBe('◆ Mission Control · production · main 9d6bd09 · "CHORE: Release to production"');
    expect(plain(drawEvent({ kind: "job", run: done, job: job("backend", "completed", "success"), state: "success" }))).toBe("├─✓ backend              1m 30s  norave-mac-2");
    expect(plain(drawEvent({ kind: "job", run: done, job: job("frontend", "in_progress"), state: "running" }))).toBe("├─● frontend            started  norave-mac-2");
    expect(plain(drawEvent({ kind: "run-end", run: done, state: "success" }))).toBe("└─✓ Mission Control production passed in 8m 0s");
  });
});

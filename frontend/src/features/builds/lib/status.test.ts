import { describe, expect, it } from "vitest";

import type { Job } from "../api/schemas";
import { ago, columns, isStuck, jobLabel, pairSteps, shortDuration, stateOf, stepLabel } from "./status";

const job = (name: string): Job => ({ id: name.length, name, status: "completed", conclusion: "success", runner: null, startedAt: null, completedAt: null, url: "", steps: [] });

describe("builds status", () => {
  it("reads GitHub's status and conclusion as one state", () => {
    expect(stateOf("in_progress", null)).toBe("running");
    expect(stateOf("queued", null)).toBe("queued");
    expect(stateOf("waiting", null)).toBe("queued");
    expect(stateOf("completed", "success")).toBe("success");
    expect(stateOf("completed", "skipped")).toBe("skipped");
    expect(stateOf("completed", "cancelled")).toBe("cancelled");
    expect(stateOf("completed", "failure")).toBe("failure");
    expect(stateOf("completed", "timed_out")).toBe("failure");
  });

  it("writes durations the way GitHub does", () => {
    const t = "2026-11-30T10:00:00Z";
    expect(shortDuration(t, "2026-11-30T10:00:06Z")).toBe("6s");
    expect(shortDuration(t, "2026-11-30T10:03:40Z")).toBe("3m 40s");
    expect(shortDuration(t, "2026-11-30T11:02:10Z")).toBe("1h 2m");
    expect(shortDuration(t, null, Date.parse("2026-11-30T10:00:30Z"))).toBe("30s");
    expect(shortDuration(null, null)).toBe("");
  });

  it("says how long ago a run started", () => {
    const now = Date.parse("2026-11-30T10:00:00Z");
    expect(ago("2026-11-30T09:59:40Z", now)).toBe("just now");
    expect(ago("2026-11-30T09:59:00Z", now)).toBe("1 minute ago");
    expect(ago("2026-11-30T07:00:00Z", now)).toBe("3 hours ago");
    expect(ago("2026-11-26T10:00:00Z", now)).toBe("4 days ago");
  });

  it("lays the CI jobs out in GitHub's columns, with unknown jobs after", () => {
    const cols = columns([job("deploy-production"), job("frontend"), job("changes"), job("backup"), job("backend"), job("deploy-staging")]);
    expect(cols.map((c) => c.map((j) => j.name))).toEqual([["changes"], ["frontend", "backend"], ["deploy-production", "deploy-staging"], ["backup"]]);
    expect(columns([])).toEqual([]);
  });

  it("pairs named steps with their log parts by order, leaving out steps that did not run", () => {
    const step = (name: string, status = "completed", conclusion: string | null = "success") => ({ name, status, conclusion });
    const steps = [step("Set up job"), step("Run actions/checkout@v7"), step("Skipped one", "completed", "skipped"), step("Build and push the API image"), step("Deploy the API", "in_progress", null), step("Deploy the website", "pending", null), step("Post Run actions/checkout@v7"), step("Complete job")];
    const logs = [{ title: "Set up job" }, { title: "Run actions/checkout@v7" }, { title: "Run docker/build-push-action@v7" }, { title: "Run gcloud run deploy" }, { title: "Post job cleanup" }, { title: "Run '/x/actions-runner/cleanup.sh'" }];
    const rows = pairSteps(steps, logs).map((r) => [r.step?.name ?? "-", r.log?.title ?? "-"]);
    expect(rows).toEqual([
      ["Set up job", "Set up job"],
      ["Run actions/checkout@v7", "Run actions/checkout@v7"],
      ["Skipped one", "-"],
      ["Build and push the API image", "Run docker/build-push-action@v7"],
      ["Deploy the API", "Run gcloud run deploy"],
      ["Deploy the website", "-"],
      ["-", "Post job cleanup"],
      ["-", "Run '/x/actions-runner/cleanup.sh'"],
    ]);
  });

  it("still pairs when GitHub printed nothing before the first step", () => {
    const rows = pairSteps([{ name: "Set up job", status: "completed", conclusion: "success" }, { name: "Test", status: "completed", conclusion: "success" }], [{ title: "Run npm test" }]);
    expect(rows.map((r) => [r.step?.name, r.log?.title])).toEqual([["Set up job", undefined], ["Test", "Run npm test"]]);
  });

  it("calls a build stuck only when it waited three minutes while the Mac was online and free", () => {
    const now = Date.parse("2026-11-30T10:00:00Z");
    const queued = { status: "queued", startedAt: "2026-11-30T09:56:00Z" };
    const free = { online: true, busy: false };
    expect(isStuck(queued, free, now)).toBe(true);
    expect(isStuck({ ...queued, startedAt: "2026-11-30T09:58:30Z" }, free, now)).toBe(false); // not long enough
    expect(isStuck(queued, { online: true, busy: true }, now)).toBe(false); // the Mac is on another job
    expect(isStuck(queued, { online: false, busy: false }, now)).toBe(false); // the Mac is away: it waits, it is not stuck
    expect(isStuck(queued, null, now)).toBe(false);
    expect(isStuck({ ...queued, status: "in_progress" }, free, now)).toBe(false);
    expect(isStuck({ ...queued, status: "completed" }, free, now)).toBe(false);
  });

  it("names jobs and steps in plain words", () => {
    expect(jobLabel("deploy-staging")).toBe("Deploy staging");
    expect(stepLabel("Run npm test")).toBe("Run npm test");
    expect(stepLabel("Run database migrations")).toBe("Run database migrations");
    expect(stepLabel("Post job cleanup")).toBe("Clean up");
    expect(stepLabel("Run '/Users/someone/actions-runner/cleanup.sh'")).toBe("Tidy up the Mac");
    expect(stepLabel("Set up job")).toBe("Set up job");
  });
});

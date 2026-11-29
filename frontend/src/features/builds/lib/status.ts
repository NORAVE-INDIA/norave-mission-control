import type { Job } from "../api/schemas";

export type State = "success" | "failure" | "running" | "queued" | "skipped" | "cancelled";

/** GitHub's status and conclusion pair, as one state the page draws. */
export function stateOf(status: string, conclusion: string | null): State {
  if (status === "in_progress") return "running";
  if (status !== "completed") return "queued";
  if (conclusion === "success") return "success";
  if (conclusion === "skipped" || conclusion === "neutral") return "skipped";
  if (conclusion === "cancelled") return "cancelled";
  return "failure";
}

export const STATE_LABEL: Record<State, string> = {
  success: "Passed",
  failure: "Failed",
  running: "Running",
  queued: "Waiting",
  skipped: "Skipped",
  cancelled: "Stopped",
};

/** 6s, 3m 40s, 1h 2m: how GitHub writes a duration. */
export function shortDuration(from: string | null, to: string | null, now = Date.now()): string {
  if (!from) return "";
  const end = to ? Date.parse(to) : now;
  const s = Math.max(0, Math.round((end - Date.parse(from)) / 1000));
  if (s < 60) return `${s}s`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m}m ${s % 60}s`;
  return `${Math.floor(m / 60)}h ${m % 60}m`;
}

/** just now, 5 minutes ago, 3 hours ago, 4 days ago. */
export function ago(iso: string, now = Date.now()): string {
  const m = Math.floor((now - Date.parse(iso)) / 60_000);
  if (m < 1) return "just now";
  const say = (n: number, w: string) => `${n} ${w}${n === 1 ? "" : "s"} ago`;
  if (m < 60) return say(m, "minute");
  const h = Math.floor(m / 60);
  return h < 24 ? say(h, "hour") : say(Math.floor(h / 24), "day");
}

// The order the CI workflow runs its jobs in: each inner list is one column of the graph.
const STAGES = [["changes"], ["backend", "frontend"], ["deploy-staging", "deploy-production"]];

/** Jobs laid out in columns, left to right, like GitHub's graph. Unknown jobs follow, one column each. */
export function columns(jobs: Job[]): Job[][] {
  const known = STAGES.map((names) => jobs.filter((j) => names.includes(j.name))).filter((c) => c.length > 0);
  const rest = jobs.filter((j) => !STAGES.flat().includes(j.name)).map((j) => [j]);
  return [...known, ...rest];
}

/** deploy-staging becomes Deploy staging. */
export function jobLabel(name: string): string {
  const words = name.replace(/[-_]+/g, " ").trim();
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/** A step title in plain words: GitHub's "Run " prefix dropped, the Mac's clean up named. */
export function stepLabel(title: string): string {
  if (title.includes("actions-runner/cleanup.sh")) return "Tidy up the Mac";
  if (title === "Post job cleanup") return "Clean up";
  return title.replace(/^Run /, "");
}

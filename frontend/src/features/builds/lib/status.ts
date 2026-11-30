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

/**
 * A step title as GitHub writes it, with the two parts only the Mac has named in plain words. The
 * "Run " prefix stays: dropping it also cut named steps such as "Run database migrations".
 */
export function stepLabel(title: string): string {
  if (title.includes("actions-runner/cleanup.sh")) return "Tidy up the Mac";
  if (title === "Post job cleanup") return "Clean up";
  return title;
}

type StepLike = { name: string; status: string; conclusion: string | null };
type LogLike = { title: string };
const AFTER = /^(Post |Complete (job|runner)$)/;

/**
 * Pairs GitHub's steps with the parts of the log, in order. Matching by title fails for named steps:
 * "Build and push the API image" is printed as "Run docker/build-push-action@v7". Steps that did not
 * run (skipped, or not started yet) print nothing, so they are left out of the pairing. The log's
 * clean up parts follow, with no step of their own.
 */
export function pairSteps<S extends StepLike, L extends LogLike>(steps: S[], logs: L[]): { step?: S; log?: L }[] {
  const main = steps.filter((s) => !AFTER.test(s.name));
  const ran = main.filter((s) => s.status === "in_progress" || (s.status === "completed" && s.conclusion !== "skipped"));
  const cut = logs.findIndex((l) => l.title === "Post job cleanup");
  const logMain = cut < 0 ? logs : logs.slice(0, cut);
  const paired = new Map<S, L>();
  // "Set up job" by name: GitHub may print nothing before the first step, and then there is no such part.
  const setup = ran.find((s) => s.name === "Set up job");
  const setupLog = logMain.find((l) => l.title === "Set up job");
  if (setup && setupLog) paired.set(setup, setupLog);
  const restSteps = ran.filter((s) => s !== setup);
  const restLogs = logMain.filter((l) => l !== setupLog);
  restSteps.forEach((s, i) => {
    if (restLogs[i]) paired.set(s, restLogs[i]);
  });
  const rows: { step?: S; log?: L }[] = main.map((s) => ({ step: s, log: paired.get(s) }));
  for (const l of restLogs.slice(restSteps.length)) rows.push({ log: l });
  for (const l of cut < 0 ? [] : logs.slice(cut)) rows.push({ log: l });
  return rows;
}

// Long enough that GitHub has had every chance to hand the build over.
export const STUCK_MS = 3 * 60_000;

/**
 * A build is stuck when it has waited a while although the Mac is online and free. That happens when
 * GitHub handed it to a connection the runner no longer has (for example just after a restart): it
 * then never starts on its own, and only cancelling and running it again moves it.
 */
export function isStuck(run: { status: string; startedAt: string }, runner: { online: boolean; busy: boolean } | null | undefined, now: number): boolean {
  if (run.status === "completed" || run.status === "in_progress" || !runner?.online || runner.busy) return false;
  return now - Date.parse(run.startedAt) >= STUCK_MS;
}

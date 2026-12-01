import { type State, shortDuration, stateOf } from "../lib/status";
import type { Send, Snapshot } from "./hub";

/**
 * Builds and deploys in the `npm run norave` terminal, drawn like GitHub's job graph:
 *
 *   Nov 30 10:30:01 AM  BUILD  ◆ Mission Control · production · main 9d6bd09 · "CHORE: Release to production"
 *   Nov 30 10:30:48 AM  BUILD  ├─✓ changes             46s  norave-mac-2
 *   Nov 30 10:32:30 AM  BUILD  ├─✗ backend          1m 30s  norave-mac
 *   Nov 30 10:32:31 AM  BUILD  └─✗ Mission Control production failed in 2m 30s
 *
 * Only changes are printed, never the history from before the server started.
 */
type Run = Snapshot["runs"][number];
type Job = Snapshot["jobs"][string][number];

export type BuildEvent =
  | { kind: "run-start"; run: Run }
  | { kind: "job"; run: Run; job: Job; state: State }
  | { kind: "run-end"; run: Run; state: State };

const keyOf = (r: Run) => `${r.repo}-${r.id}`;

/** What happened between two updates: builds that started or finished, and jobs that started or ended. */
export function buildEvents(before: Snapshot | undefined, after: Snapshot): BuildEvent[] {
  if (!before) return []; // the first update is only the starting point
  const out: BuildEvent[] = [];
  const was = new Map(before.runs.map((r) => [keyOf(r), r]));
  for (const run of [...after.runs].reverse()) {
    const old = was.get(keyOf(run));
    if (!old && run.status !== "completed") out.push({ kind: "run-start", run });
    const oldJobs = new Map((before.jobs[keyOf(run)] ?? []).map((j) => [j.id, j]));
    for (const job of after.jobs[keyOf(run)] ?? []) {
      const prev = oldJobs.get(job.id);
      const state = stateOf(job.status, job.conclusion);
      const prevState = prev ? stateOf(prev.status, prev.conclusion) : "queued";
      if (state !== prevState && state !== "queued") out.push({ kind: "job", run, job, state });
    }
    if (old && old.status !== "completed" && run.status === "completed") out.push({ kind: "run-end", run, state: stateOf(run.status, run.conclusion) });
  }
  return out;
}

// Terminal colours, as the API's own log lines use them.
const paint = (code: string) => (text: string) => `\u001b[${code}m${text}\u001b[0m`;
const dim = paint("2");
const bold = paint("1");
const cyan = paint("36");
const MARK: Record<State, string> = {
  success: paint("32")("✓"),
  failure: paint("31")("✗"),
  running: paint("33")("●"),
  queued: dim("○"),
  skipped: dim("⊘"),
  cancelled: dim("⏹"),
};
const APP = { mc: "Mission Control", store: "Store" } as const;

function kind(run: Run): string {
  if (run.branch === "main") return "production";
  if (run.branch === "stage") return "staging";
  return run.workflow;
}

const stamp = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric", hour: "numeric", minute: "2-digit", second: "2-digit", hour12: true, timeZone: "Asia/Kolkata" });

/** One event as one terminal line, without the time and label in front. */
export function drawEvent(e: BuildEvent, now = Date.now()): string {
  const app = APP[e.run.repo];
  if (e.kind === "run-start") return `${bold(`◆ ${app} · ${kind(e.run)} · ${e.run.branch} ${e.run.sha}`)} ${dim(`· "${e.run.title}"`)}`;
  if (e.kind === "run-end") {
    const words = e.state === "success" ? "passed" : e.state === "cancelled" ? "was cancelled" : "failed";
    return `└─${MARK[e.state]} ${bold(`${app} ${kind(e.run)} ${words}`)} in ${shortDuration(e.run.startedAt, e.run.updatedAt)}`;
  }
  const time = e.state === "running" ? "started" : shortDuration(e.job.startedAt, e.job.completedAt, now);
  return `├─${MARK[e.state]} ${e.job.name.padEnd(18)} ${time.padStart(8)}  ${dim(e.job.runner ?? "")}`.trimEnd();
}

const lead = () => `${dim(stamp.format(new Date()).replace(",", ""))}  ${cyan("BUILD")}  `;
const print = (line: string) => process.stdout.write(`${line}\n`);

/** A plain notice in the same terminal style, for example when a build is resumed. */
export function sayLine(text: string) {
  print(`${lead()}${paint("33")("↻")} ${text}`);
}

/** The listener that prints build events to the server's terminal. */
export function terminalLogger(): Send {
  let last: Snapshot | undefined;
  return (event, data) => {
    if (event !== "builds") return;
    const next = data as Snapshot;
    if (!last) {
      const going = next.runs.filter((r) => r.status !== "completed").length;
      print(`${lead()}${dim(going ? `Watching builds on the team Mac, ${going} running now` : "Watching builds on the team Mac")}`);
    }
    for (const e of buildEvents(last, next)) print(lead() + drawEvent(e));
    last = next;
  };
}

// Words for the Jobs card on System (Phase 13a1). No React.

import { formatClock, formatStamp, formatUptime } from "@/lib/format";

import type { JobRow, JobsReport } from "../api/jobs";

export const EVERY_WORDS: Record<JobRow["every"], string> = {
  tick: "Every 30 minutes",
  day: "Once a day, after 3 AM",
  backup: "Every three days at 2 AM, on the live database",
};

/** How long a run took, in plain words. */
export function tookText(ms: number): string {
  if (ms < 1000) return "under a second";
  return formatUptime(ms / 1000);
}

/** The last run in one line: when, and how it went. */
export function lastRunText(j: JobRow): string {
  if (!j.last_at || j.last_outcome === "") return "Not run here yet";
  const when = formatStamp(j.last_at);
  if (j.last_outcome === "failed") return `Did not finish, ${when}`;
  if (j.last_outcome === "skipped") return `Skipped, not set up here yet, ${when}`;
  return `Done ${when}, took ${tookText(j.last_ms)}`;
}

/** Whether the scheduler is running, in one sentence, and whether that needs a look. */
export function schedulerText(r: JobsReport): { text: string; bad: boolean } {
  if (!r.scheduled) return { text: "Here jobs run only when started by hand. On the live sites a scheduler starts them every 30 minutes.", bad: false };
  if (r.stopped_since) return { text: `The scheduler has not run since ${formatStamp(r.stopped_since)}.`, bad: true };
  if (!r.last_tick_at) return { text: "The scheduler has not run yet.", bad: false };
  return { text: `The scheduler last ran ${formatStamp(r.last_tick_at)}.`, bad: false };
}

/** The jobs with something wrong first (the last run did not finish, or one did in the last day), then in run order. */
export function jobsInOrder(jobs: JobRow[]): JobRow[] {
  const bad = (j: JobRow) => j.last_outcome === "failed" || j.failed_day > 0;
  return [...jobs.filter(bad), ...jobs.filter((j) => !bad(j))];
}

/** When a job runs next: the time for the half hourly ones, the day too for daily ones, as it may be tomorrow. */
export function nextText(j: JobRow): string {
  // A time already past (an old answer kept on screen) is no promise.
  if (!j.next_at || new Date(j.next_at) < new Date()) return "";
  return `next about ${j.every === "tick" ? formatClock(new Date(j.next_at)) : formatStamp(j.next_at)}`;
}

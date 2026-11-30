import { stateOf } from "../lib/status";
import { ORG, REPOS, gh, ghJson } from "./github";
import type { Send, Snapshot } from "./hub";

/**
 * Picks a build back up after the internet dropped. GitHub cannot resume a job half way, but it can
 * re-run only the failed jobs of a build and keep the passed ones, which is the checkpoint: a deploy
 * that failed when the connection went is run again, the checks that passed are not. Deploy steps are
 * safe to repeat (same image tag, migrations that skip what is done).
 *
 * Only failures GitHub itself blames on the network are resumed, never a failing test or build, and a
 * build is resumed at most twice (GitHub's own attempt count, so it holds across restarts).
 */
const NETWORK = new RegExp(
  [
    "lost communication with the server",
    "could not reach github", // the production gate, when it cannot read the staging result
    "could not resolve host",
    "no such host",
    "temporary failure in name resolution",
    "network is unreachable",
    "i/o timeout",
    "tls handshake timeout",
    "connection reset",
    "connection refused",
    "unexpected eof",
    "econnreset",
    "etimedout",
    "enotfound",
    "eai_again",
  ].join("|"),
  "i",
);
export const MAX_ATTEMPTS = 3; // the first run plus two resumes
const ONLINE_EVERY_MS = 30_000;
const ONLINE_FOR_MS = 30 * 60_000;

/** True when GitHub's notes on a failed job say the network, not the code, made it fail. */
export function isNetworkFailure(notes: string[]): boolean {
  return notes.some((n) => NETWORK.test(n));
}

type Run = Snapshot["runs"][number];
const keyOf = (r: Run) => `${r.repo}-${r.id}`;

/** Builds that just finished failed, with the ids of their failed jobs. */
export function newlyFailed(before: Snapshot | undefined, after: Snapshot): { run: Run; jobs: number[] }[] {
  if (!before) return [];
  const was = new Map(before.runs.map((r) => [keyOf(r), r]));
  return after.runs.flatMap((run) => {
    const old = was.get(keyOf(run));
    if (!old || old.status === "completed" || stateOf(run.status, run.conclusion) !== "failure") return [];
    const jobs = (after.jobs[keyOf(run)] ?? []).filter((j) => stateOf(j.status, j.conclusion) === "failure").map((j) => j.id);
    return [{ run, jobs }];
  });
}

async function online(): Promise<boolean> {
  try {
    return (await gh("/rate_limit")).ok;
  } catch {
    return false;
  }
}

/** Waits for the internet to come back (checking every 30 seconds, for up to 30 minutes). */
async function waitOnline(): Promise<boolean> {
  for (let waited = 0; waited <= ONLINE_FOR_MS; waited += ONLINE_EVERY_MS) {
    if (await online()) return true;
    await new Promise((r) => setTimeout(r, ONLINE_EVERY_MS));
  }
  return false;
}

/** The listener that resumes network failed builds. `say` writes a line to the terminal log. */
export function autoResume(say: (line: string) => void): Send {
  let last: Snapshot | undefined;
  const busy = new Set<string>();
  return (event, data) => {
    if (event !== "builds") return;
    const next = data as Snapshot;
    for (const { run, jobs } of newlyFailed(last, next)) {
      if (busy.has(keyOf(run)) || (run.attempt ?? 1) >= MAX_ATTEMPTS) continue;
      busy.add(keyOf(run));
      void resume(run, jobs, say).finally(() => busy.delete(keyOf(run)));
    }
    last = next;
  };
}

async function resume(run: Run, jobs: number[], say: (line: string) => void) {
  const repo = REPOS[run.repo];
  try {
    const notes = (
      await Promise.all(jobs.map((id) => ghJson<{ message: string }[]>(`/repos/${ORG}/${repo}/check-runs/${id}/annotations`).catch(() => [])))
    ).flat().map((n) => n.message);
    if (!isNetworkFailure(notes)) return; // a real failure: left for a person to read
    say(`The internet dropped during ${run.repo === "mc" ? "Mission Control" : "the store"} ${run.branch}. Waiting for it to come back to resume the failed jobs.`);
    if (!(await waitOnline())) {
      say("The internet did not come back within 30 minutes. Use Re-run failed jobs on the Builds page once it does.");
      return;
    }
    const res = await gh(`/repos/${ORG}/${repo}/actions/runs/${run.id}/rerun-failed-jobs`, "POST");
    say(res.ok ? "Internet is back. The failed jobs are running again; the jobs that passed are kept." : `GitHub refused to resume the failed jobs (${res.status}). Use Re-run failed jobs on the Builds page.`);
  } catch (err) {
    say(`Could not resume the failed jobs: ${err instanceof Error ? err.message : "unknown error"}. Use Re-run failed jobs on the Builds page.`);
  }
}

import { connection } from "next/server";

import { parseLog } from "@/features/builds/lib/parse-log";
import { ORG, REPOS, type RepoKey, gh, ghJson, isLocalRequest } from "@/features/builds/server/github";
import { hub } from "@/features/builds/server/hub";
import { readLive } from "@/features/builds/server/live";
import { macStats } from "@/features/builds/server/mac";

/**
 * The local Builds page's data, read live from GitHub. It exists only under `next dev` on the
 * owner's Mac: staging and production build with NODE_ENV=production and answer 404.
 *   GET /api/builds                     runner status and the latest runs of both apps
 *   GET /api/builds?repo=mc&run=123     the jobs and steps of one run
 *   GET /api/builds?repo=mc&job=456     one job's log, split into its steps
 *   GET /api/builds?repo=mc&job=456&live=deploy-staging   the running job's lines so far, read on the Mac
 *   GET /api/builds?mac=1               this Mac's CPU, memory and disk, read locally (no GitHub call)
 *   POST /api/builds?repo=mc&run=123    cancel a run that is still going
 *   POST /api/builds?repo=mc&run=123&action=restart   cancel a stuck run and start it again
 * Open tabs get live news from /api/builds/stream instead of asking again and again.
 */
type GhStep = { number: number; name: string; status: string; conclusion: string | null; started_at: string | null; completed_at: string | null };
type GhJob = {
  id: number; name: string; status: string; conclusion: string | null; runner_name: string | null;
  started_at: string | null; completed_at: string | null; html_url: string; steps?: GhStep[];
};

const json = (body: unknown, status = 200) => Response.json(body, { status, headers: { "cache-control": "no-store" } });
const fail = (message: string, status: number) => json({ error: { code: status === 404 ? "NOT_FOUND" : "BAD_REQUEST", message } }, status);

export async function GET(request: Request) {
  await connection();
  if (process.env.NODE_ENV !== "development" || !isLocalRequest(request)) return fail("This address does not exist.", 404);

  const q = new URL(request.url).searchParams;
  const repoKey = q.get("repo");
  const run = q.get("run");
  const job = q.get("job");
  try {
    if (q.has("mac")) return json(await macStats());
    if (run || job) {
      if (!repoKey || !Object.hasOwn(REPOS, repoKey)) return fail("Pick Mission Control or the store.", 400);
      const id = run ?? job ?? "";
      if (!/^\d{1,20}$/.test(id)) return fail("That build number is not valid.", 400);
      const repo = REPOS[repoKey as RepoKey];
      const live = q.get("live");
      if (job && live) return json({ ready: false, live: true, steps: (await readLive(repo, live)) ?? [], notes: [] });
      return run ? json(await jobs(repo, id)) : json(await log(repo, id));
    }
    return json(await hub.latest());
  } catch (err) {
    console.error("[builds]", err instanceof Error ? err.message : err);
    return json({ error: { code: "GITHUB", message: "GitHub could not be reached. Check the internet and the GitHub login on this Mac." } }, 502);
  }
}

async function jobs(repo: string, id: string) {
  const res = await ghJson<{ jobs: GhJob[] }>(`/repos/${ORG}/${repo}/actions/runs/${id}/jobs?per_page=50`);
  return {
    jobs: res.jobs.map((j) => ({
      id: j.id, name: j.name, status: j.status, conclusion: j.conclusion, runner: j.runner_name,
      startedAt: j.started_at, completedAt: j.completed_at, url: j.html_url,
      steps: (j.steps ?? []).map((s) => ({ number: s.number, name: s.name, status: s.status, conclusion: s.conclusion, startedAt: s.started_at, completedAt: s.completed_at })),
    })),
  };
}

async function log(repo: string, id: string) {
  // A job's notes (its annotations) carry GitHub's own reason, for example a job it never started.
  const [res, notes] = await Promise.all([
    gh(`/repos/${ORG}/${repo}/actions/jobs/${id}/logs`),
    ghJson<{ annotation_level: string; message: string }[]>(`/repos/${ORG}/${repo}/check-runs/${id}/annotations`)
      .then((a) => a.map((n) => ({ level: n.annotation_level, message: n.message })))
      .catch(() => []),
  ]);
  // GitHub hands the log over only once the job has finished, and never for a job that did not start.
  if (res.status === 404 || res.status === 410) return { ready: false, steps: [], notes };
  if (!res.ok) throw new Error(`GitHub answered ${res.status} for the log of job ${id}`);
  return { ready: true, steps: parseLog(await res.text()), notes };
}

/**
 * Cancels a run, or starts a stuck one again (?action=restart). Only from this page on this Mac:
 * another site open in the browser cannot send it.
 */
export async function POST(request: Request) {
  await connection();
  if (process.env.NODE_ENV !== "development" || !isLocalRequest(request)) return fail("This address does not exist.", 404);
  const origin = request.headers.get("origin");
  if (!origin || new URL(origin).host !== request.headers.get("host")) return fail("Only from the Builds page.", 403);

  const q = new URL(request.url).searchParams;
  const repoKey = q.get("repo");
  const run = q.get("run") ?? "";
  if (!repoKey || !Object.hasOwn(REPOS, repoKey)) return fail("Pick Mission Control or the store.", 400);
  if (!/^\d{1,20}$/.test(run)) return fail("That build number is not valid.", 400);
  const path = `/repos/${ORG}/${REPOS[repoKey as RepoKey]}/actions/runs/${run}`;
  const restart = q.get("action") === "restart";
  try {
    const res = await gh(`${path}/cancel`, "POST");
    // 409: GitHub says the run already finished, so there is nothing left to stop.
    if (res.status === 409 && !restart) return fail("This build has already finished.", 409);
    if (!res.ok && res.status !== 409) throw new Error(`GitHub answered ${res.status} when cancelling run ${run}`);
    if (restart) {
      // GitHub re-runs only a finished run: wait for the cancel to land, then start it again.
      if (!(await finished(path))) return fail("GitHub has not stopped the old build yet. Try again in a minute.", 409);
      const again = await gh(`${path}/rerun`, "POST");
      if (!again.ok) throw new Error(`GitHub answered ${again.status} when re-running run ${run}`);
    }
    hub.changed();
    return json(restart ? { restarted: true } : { cancelled: true }, 202);
  } catch (err) {
    console.error("[builds]", err instanceof Error ? err.message : err);
    const message = restart ? "GitHub could not start this build again. Try again, or re-run it on GitHub." : "GitHub could not cancel this build. Try again, or cancel it on GitHub.";
    return json({ error: { code: "GITHUB", message } }, 502);
  }
}

/** Waits up to a minute for GitHub to report the run as finished. */
async function finished(path: string): Promise<boolean> {
  for (let i = 0; i < 20; i++) {
    const r = await ghJson<{ status: string }>(path);
    if (r.status === "completed") return true;
    await new Promise((done) => setTimeout(done, 3000));
  }
  return false;
}

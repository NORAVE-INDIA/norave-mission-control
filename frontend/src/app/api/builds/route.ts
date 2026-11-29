import { connection } from "next/server";

import { parseLog } from "@/features/builds/lib/parse-log";
import { ORG, REPOS, RUNNER, type RepoKey, gh, ghJson } from "@/features/builds/server/github";

/**
 * The local Builds page's data, read live from GitHub. It exists only under `next dev` on the
 * owner's Mac: staging and production build with NODE_ENV=production and answer 404.
 *   GET /api/builds                     runner status and the latest runs of both apps
 *   GET /api/builds?repo=mc&run=123     the jobs and steps of one run
 *   GET /api/builds?repo=mc&job=456     one job's log, split into its steps
 */
type GhRun = {
  id: number; name: string; display_title: string; head_branch: string; head_sha: string; event: string;
  status: string; conclusion: string | null; run_started_at: string; updated_at: string; html_url: string;
  actor: { login: string } | null;
};
type GhStep = { number: number; name: string; status: string; conclusion: string | null; started_at: string | null; completed_at: string | null };
type GhJob = {
  id: number; name: string; status: string; conclusion: string | null; runner_name: string | null;
  started_at: string | null; completed_at: string | null; html_url: string; steps?: GhStep[];
};

const json = (body: unknown, status = 200) => Response.json(body, { status, headers: { "cache-control": "no-store" } });
const fail = (message: string, status: number) => json({ error: { code: status === 404 ? "NOT_FOUND" : "BAD_REQUEST", message } }, status);

export async function GET(request: Request) {
  await connection();
  if (process.env.NODE_ENV !== "development") return fail("This address does not exist.", 404);

  const q = new URL(request.url).searchParams;
  const repoKey = q.get("repo");
  const run = q.get("run");
  const job = q.get("job");
  try {
    if (run || job) {
      if (!repoKey || !(repoKey in REPOS)) return fail("Pick Mission Control or the store.", 400);
      const id = run ?? job ?? "";
      if (!/^\d{1,20}$/.test(id)) return fail("That build number is not valid.", 400);
      const repo = REPOS[repoKey as RepoKey];
      return run ? json(await jobs(repo, id)) : json(await log(repo, id));
    }
    return json(await overview());
  } catch (err) {
    console.error("[builds]", err instanceof Error ? err.message : err);
    return json({ error: { code: "GITHUB", message: "GitHub could not be reached. Check the internet and the GitHub login on this Mac." } }, 502);
  }
}

async function overview() {
  const [runners, ...lists] = await Promise.all([
    ghJson<{ runners: { name: string; status: string; busy: boolean }[] }>(`/orgs/${ORG}/actions/runners`).catch(() => null),
    ...Object.entries(REPOS).map(async ([key, repo]) => {
      const res = await ghJson<{ workflow_runs: GhRun[] }>(`/repos/${ORG}/${repo}/actions/runs?per_page=12`);
      return res.workflow_runs.map((r) => ({
        repo: key, id: r.id, workflow: r.name, title: r.display_title, branch: r.head_branch, sha: r.head_sha.slice(0, 7),
        event: r.event, actor: r.actor?.login ?? null, status: r.status, conclusion: r.conclusion,
        startedAt: r.run_started_at, updatedAt: r.updated_at, url: r.html_url,
      }));
    }),
  ]);
  const mac = runners?.runners.find((r) => r.name === RUNNER);
  return {
    runner: mac ? { name: RUNNER, online: mac.status === "online", busy: mac.busy } : null,
    runs: lists.flat().sort((a, b) => b.startedAt.localeCompare(a.startedAt)),
  };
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
  const res = await gh(`/repos/${ORG}/${repo}/actions/jobs/${id}/logs`);
  // GitHub hands the log over only once the job has finished.
  if (res.status === 404 || res.status === 410) return { ready: false, steps: [] };
  if (!res.ok) throw new Error(`GitHub answered ${res.status} for the log of job ${id}`);
  return { ready: true, steps: parseLog(await res.text()) };
}

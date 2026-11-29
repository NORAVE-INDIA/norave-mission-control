import { readdir, readFile } from "node:fs/promises";
import { homedir } from "node:os";
import { join } from "node:path";

import { type LogStep, parseLog } from "../lib/parse-log";
import { RUNNER_FOLDERS } from "../lib/runner";

/**
 * Live log of the job the team Mac is running now. GitHub's public API hands a log over only once
 * the job ends, but while a job runs the runner keeps the whole job log in its pages folder, in the
 * same format, flushed a few lines at a time. It uploads and deletes the files when the job ends,
 * so they only ever hold the current job.
 *
 * File names are <timeline>_<record>_<page>.log. The job's own record starts with "Current runner
 * version"; the per step records beside it repeat parts of it and are ignored.
 */
export const RUNNER_PAGES = RUNNER_FOLDERS.map((f) => join(homedir(), f, "_diag", "pages"));

const NAME = /^([0-9a-f-]{36})_([0-9a-f-]{36})_(\d+)\.log$/;

const JOB_START = /^\uFEFF?\S+Z Current runner version/;

type Page = { record: string; page: number; file: string };

/** The job log from a set of page files: the job record's pages in order, joined. */
export function joinJobPages(pages: { record: string; page: number; text: string }[]): string | null {
  const job = pages.find((p) => p.page === 1 && JOB_START.test(p.text));
  if (!job) return null;
  return pages
    .filter((p) => p.record === job.record)
    .sort((a, b) => a.page - b.page)
    .map((p) => p.text)
    .join("");
}

/** True when the joined log belongs to `job` of `repo` (names the runner prints in every job log). */
export function belongsTo(log: string, repo: string, job: string): boolean {
  const name = /Complete job name: (.+)/.exec(log)?.[1]?.trim();
  return name === job && log.includes(`NORAVE-INDIA/${repo}`);
}

/** The running job's steps so far, or null when the Mac is not running that job right now. */
export async function readLive(repo: string, job: string): Promise<LogStep[] | null> {
  // Each runner keeps its own pages; the job is looked for in every one of them.
  for (const dir of RUNNER_PAGES) {
    const steps = await readLiveIn(dir, repo, job);
    if (steps) return steps;
  }
  return null;
}

async function readLiveIn(dir: string, repo: string, job: string): Promise<LogStep[] | null> {
  const names = await readdir(dir).catch(() => [] as string[]);
  const found: Page[] = names.flatMap((n) => {
    const m = NAME.exec(n);
    return m ? [{ record: m[2]!, page: Number(m[3]), file: join(dir, n) }] : [];
  });
  // The runner uploads and deletes a page at any moment: a page gone mid read is simply skipped,
  // and the next update (about a second later) reads whatever is there then.
  const pages = await Promise.all(found.map(async (p) => ({ ...p, text: await readFile(p.file, "utf8").catch(() => "") })));
  const log = joinJobPages(pages.filter((p) => p.text));
  if (!log || !belongsTo(log, repo, job)) return null;
  return parseLog(log);
}

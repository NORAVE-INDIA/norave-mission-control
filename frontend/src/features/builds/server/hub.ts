import { type FSWatcher, watch } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";

import { isMac, RUNNER, RUNNER_FOLDERS } from "../lib/runner";
import { ORG, REPOS, type RepoKey, ghJson } from "./github";
import { RUNNER_PAGES } from "./live";
import { macStats } from "./mac";

/**
 * One shared source of build news for every open Builds tab, so the browser never polls.
 * GitHub is asked only when the Mac's runner writes to its activity folder (a job started,
 * moved on or finished), plus a slow safety check for jobs that run on GitHub's own servers.
 * The Mac's numbers are read every few seconds while a page is open. Locally the terminal logger
 * listens from server start, so builds are logged to `npm run norave` even with no page open.
 */
export type Send = (event: "builds" | "mac" | "log", data: unknown) => void;
/** mac: this listener wants the Mac numbers (a page does; the terminal logger does not). */
type Wants = { mac: boolean };

type GhRun = {
  id: number; name: string; display_title: string; head_branch: string; head_sha: string; event: string;
  status: string; conclusion: string | null; run_started_at: string; updated_at: string; html_url: string;
  actor: { login: string } | null; run_attempt?: number;
};
type GhStep = { number: number; name: string; status: string; conclusion: string | null; started_at: string | null; completed_at: string | null };
type GhJob = {
  id: number; name: string; status: string; conclusion: string | null; runner_name: string | null;
  started_at: string | null; completed_at: string | null; html_url: string; steps?: GhStep[];
};

const RUNNER_DIRS = RUNNER_FOLDERS.map((f) => join(homedir(), f, "_diag"));
const SETTLE_MS = 1_500; // the runner writes many lines at once: let a burst land first
const MIN_GAP_MS = 4_000; // never ask GitHub more often than this, however busy the log is
const LIST_MS = 20_000; // the build list changes less often than steps: at most this often, unless a job moved on
const SAFETY_MS = 3 * 60_000; // pull requests and the backup run on GitHub, not on the Mac
const MAC_MS = 3_000;
const LOG_MS = 1_000; // new live log lines reach open tabs about once a second, read on the Mac

/** One run's jobs and steps, in the shape the page reads. */
export async function runJobs(repo: string, id: string | number) {
  const res = await ghJson<{ jobs: GhJob[] }>(`/repos/${ORG}/${repo}/actions/runs/${id}/jobs?per_page=50`);
  return res.jobs.map((j) => ({
    id: j.id, name: j.name, status: j.status, conclusion: j.conclusion, runner: j.runner_name,
    startedAt: j.started_at, completedAt: j.completed_at, url: j.html_url,
    steps: (j.steps ?? []).map((s) => ({ number: s.number, name: s.name, status: s.status, conclusion: s.conclusion, startedAt: s.started_at, completedAt: s.completed_at })),
  }));
}

/** Runner status and the latest runs of both apps, newest first. */
async function buildList() {
  const [runners, ...lists] = await Promise.all([
    ghJson<{ runners: { name: string; status: string; busy: boolean }[] }>(`/orgs/${ORG}/actions/runners`).catch(() => null),
    ...Object.entries(REPOS).map(async ([key, repo]) => {
      const res = await ghJson<{ workflow_runs: GhRun[] }>(`/repos/${ORG}/${repo}/actions/runs?per_page=12`);
      return res.workflow_runs.map((r) => ({
        repo: key as RepoKey, id: r.id, workflow: r.name, title: r.display_title, branch: r.head_branch, sha: r.head_sha.slice(0, 7),
        event: r.event, actor: r.actor?.login ?? null, status: r.status, conclusion: r.conclusion,
        startedAt: r.run_started_at, updatedAt: r.updated_at, url: r.html_url, attempt: r.run_attempt ?? 1,
      }));
    }),
  ]);
  const macs = (runners?.runners ?? []).filter((r) => isMac(r.name) && r.status === "online");
  const total = (runners?.runners ?? []).filter((r) => isMac(r.name)).length;
  const building = macs.filter((r) => r.busy).length;
  return {
    // online: at least one runner is up; busy: none of the online ones is free for the next job.
    runner: total ? { name: RUNNER, online: macs.length > 0, busy: macs.length > 0 && building === macs.length, total, building } : null,
    runs: lists.flat().sort((a, b) => b.startedAt.localeCompare(a.startedAt)),
  };
}

type List = Awaited<ReturnType<typeof buildList>>;
type Jobs = Record<string, Awaited<ReturnType<typeof runJobs>>>;
export type Snapshot = List & { jobs: Jobs };

const keyOf = (r: { repo: string; id: number }) => `${r.repo}-${r.id}`;
const going = (list: List | undefined) => (list?.runs ?? []).filter((r) => r.status !== "completed");
const moves = (jobs: Jobs) => JSON.stringify(Object.entries(jobs).sort().map(([k, js]) => [k, js.map((j) => [j.id, j.status])]));

/**
 * What every update carries: the build list, plus the jobs and steps of each build still going, so a
 * page never has to ask again. Steps change fast and are fetched on every ask; the list (three calls)
 * only on the first ask, when a job started or finished, or every LIST_MS. A busy hour with two builds
 * going is about 40 GitHub calls a minute, well inside the 5,000 an hour.
 */
export function createSource() {
  let list: List | undefined;
  let listAt = 0;
  let jobs: Jobs = {};
  const fetchJobs = async (runs: List["runs"]): Promise<Jobs> =>
    Object.fromEntries(await Promise.all(runs.map(async (r) => [keyOf(r), await runJobs(REPOS[r.repo], r.id)] as const)));
  return async (): Promise<Snapshot> => {
    const was = going(list);
    const fresh = await fetchJobs(was);
    const before: Jobs = Object.fromEntries(was.filter((r) => keyOf(r) in jobs).map((r) => [keyOf(r), jobs[keyOf(r)]!]));
    if (!list || Date.now() - listAt > LIST_MS || moves(fresh) !== moves(before)) {
      list = await buildList();
      listAt = Date.now();
      // Builds that appeared or started since: their jobs too, so nothing waits for the next ask.
      Object.assign(fresh, await fetchJobs(going(list).filter((r) => !(keyOf(r) in fresh))));
    }
    jobs = fresh;
    return { ...list, jobs };
  };
}

type Deps = { fetchOverview: () => Promise<unknown>; readMac: () => Promise<unknown>; dirs: readonly string[]; liveLogs?: readonly string[] };

// Bump when the hub code changes: a server that reloads then swaps in the new hub (see the end of the file).
const HUB_VERSION = 3;

export class Hub {
  readonly version = HUB_VERSION;
  private listeners = new Map<Send, Wants>();
  private last: { builds?: unknown; mac?: unknown } = {};
  private watchers = new Map<string, FSWatcher>();
  private logTick: ReturnType<typeof setTimeout> | null = null;
  private timers: ReturnType<typeof setInterval>[] = [];
  private settle: ReturnType<typeof setTimeout> | null = null;
  private lastAsk = 0;
  private inflight: Promise<unknown> | null = null;
  private again = false;

  constructor(private deps: Deps) {}

  /** Adds a tab. It gets the latest news at once, then every change. Returns its goodbye. */
  join(send: Send, wants: Wants = { mac: true }): () => void {
    this.listeners.set(send, wants);
    if (this.listeners.size === 1) this.start();
    // Replayed after join returns, so a tab that fails during the replay can already leave.
    queueMicrotask(() => {
      if (!this.listeners.has(send)) return;
      if (this.last.builds) send("builds", this.last.builds);
      if (this.last.mac && wants.mac) send("mac", this.last.mac);
    });
    // A tab coming back from the background gets fresh news, unless the last answer is fresh already.
    if (!this.fresh()) this.changed();
    return () => {
      if (this.listeners.delete(send) && this.listeners.size === 0) this.stop();
    };
  }

  /** Takes the open tabs and the latest news from an older copy of the hub, and stops that copy. */
  takeOver(old: Hub) {
    old.stop();
    this.last = old.last;
    this.lastAsk = old.lastAsk;
    for (const [send, wants] of old.listeners) this.listeners.set(send, wants);
    old.listeners.clear();
    if (this.listeners.size > 0) this.start();
  }

  /** The latest runs: the shared answer while fresh, else one new GitHub call that every tab also gets. */
  latest(): Promise<unknown> {
    if (this.inflight) return this.inflight;
    return this.fresh() ? Promise.resolve(this.last.builds) : this.fetchNow();
  }

  /**
   * Something happened on the runner. GitHub is asked once the burst has landed, and at most once
   * per gap: a waiting call is never pushed back, so a step that prints without pause still updates.
   */
  changed() {
    if (this.settle) return;
    const wait = Math.max(SETTLE_MS, this.lastAsk + MIN_GAP_MS - Date.now());
    this.settle = setTimeout(() => {
      this.settle = null;
      this.ask();
    }, wait);
  }

  private fresh() {
    return this.last.builds !== undefined && Date.now() - this.lastAsk < MIN_GAP_MS;
  }

  private start() {
    this.watchRunner();
    this.timers.push(
      setInterval(() => {
        this.watchRunner(); // the runner may have been set up, or its folder replaced, since
        this.ask();
      }, SAFETY_MS),
    );
    this.timers.push(setInterval(() => void this.readMac(), MAC_MS));
    void this.readMac();
  }

  /** New live log lines: tell the tabs (they reread the file on the Mac; GitHub is not asked). */
  private logChanged() {
    if (this.logTick) return;
    this.logTick = setTimeout(() => {
      this.logTick = null;
      for (const send of this.listeners.keys()) send("log", null);
    }, LOG_MS);
  }

  /** Watches every runner's activity folder and live log folder; a missing one is tried again later. */
  private watchRunner() {
    const watchOne = (path: string, onChange: () => void) => {
      if (this.watchers.has(path)) return;
      try {
        const w = watch(path, onChange);
        w.on("error", () => {
          w.close();
          this.watchers.delete(path);
        });
        this.watchers.set(path, w);
      } catch {
        // Not there yet (a runner not set up, or no job run since): the next safety check tries again.
      }
    };
    for (const dir of this.deps.dirs) watchOne(dir, () => this.changed());
    for (const dir of this.deps.liveLogs ?? []) watchOne(dir, () => this.logChanged());
  }

  private stop() {
    for (const w of this.watchers.values()) w.close();
    this.watchers.clear();
    if (this.logTick) clearTimeout(this.logTick);
    this.logTick = null;
    for (const t of this.timers) clearInterval(t);
    this.timers = [];
    if (this.settle) clearTimeout(this.settle);
    this.settle = null;
  }

  private ask() {
    if (this.listeners.size === 0) return;
    if (this.inflight) {
      this.again = true; // news arrived mid call: ask once more when it ends
      return;
    }
    this.fetchNow().catch((err: unknown) => console.error("[builds]", err instanceof Error ? err.message : err));
  }

  private fetchNow(): Promise<unknown> {
    this.lastAsk = Date.now();
    this.inflight = this.deps
      .fetchOverview()
      .then((data) => {
        this.broadcast("builds", data);
        return data;
      })
      .finally(() => {
        this.inflight = null;
        if (this.again) {
          this.again = false;
          this.changed();
        }
      });
    return this.inflight;
  }

  private async readMac() {
    if (![...this.listeners.values()].some((w) => w.mac)) return; // no page open: nobody to show it to
    try {
      this.broadcast("mac", await this.deps.readMac());
    } catch {
      // A missed reading is replaced by the next one in a few seconds.
    }
  }

  private broadcast(event: "builds" | "mac", data: unknown) {
    this.last[event] = data;
    for (const [send, wants] of this.listeners) if (event !== "mac" || wants.mac) send(event, data);
  }
}

// One hub per server, shared by every route (each may load this file on its own). Only a hub of an
// older version is replaced: the new one takes over its listeners and stops it, so old code never keeps
// running after a reload, and two copies of the same code never fight over the listeners.
const g = globalThis as unknown as { noraveBuildsHub?: Hub };
if (g.noraveBuildsHub?.version !== HUB_VERSION) {
  const next = new Hub({ fetchOverview: createSource(), readMac: macStats, dirs: RUNNER_DIRS, liveLogs: RUNNER_PAGES });
  if (g.noraveBuildsHub) next.takeOver(g.noraveBuildsHub);
  g.noraveBuildsHub = next;
}
export const hub = g.noraveBuildsHub;

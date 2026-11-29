import { type FSWatcher, watch } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";

import { ORG, REPOS, RUNNER, ghJson } from "./github";
import { RUNNER_PAGES } from "./live";
import { macStats } from "./mac";

/**
 * One shared source of build news for every open Builds tab, so the browser never polls.
 * GitHub is asked only when the Mac's runner writes to its activity folder (a job started,
 * moved on or finished), plus a slow safety check for jobs that run on GitHub's own servers.
 * The Mac's numbers are read every few seconds. Everything runs only while a tab listens.
 */
export type Send = (event: "builds" | "mac" | "log", data: unknown) => void;

type GhRun = {
  id: number; name: string; display_title: string; head_branch: string; head_sha: string; event: string;
  status: string; conclusion: string | null; run_started_at: string; updated_at: string; html_url: string;
  actor: { login: string } | null;
};

const RUNNER_DIR = join(homedir(), "actions-runner", "_diag");
const SETTLE_MS = 1_500; // the runner writes many lines at once: let a burst land first
const MIN_GAP_MS = 5_000; // never ask GitHub more often than this, however busy the log is
const SAFETY_MS = 3 * 60_000; // pull requests and the backup run on GitHub, not on the Mac
const MAC_MS = 3_000;
const LOG_MS = 1_000; // new live log lines reach open tabs about once a second, read on the Mac

/** Runner status and the latest runs of both apps, newest first. */
export async function overview() {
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

type Deps = { fetchOverview: () => Promise<unknown>; readMac: () => Promise<unknown>; dir: string; liveLog?: string };

export class Hub {
  private listeners = new Set<Send>();
  private last: { builds?: unknown; mac?: unknown } = {};
  private watcher: FSWatcher | null = null;
  private logWatcher: FSWatcher | null = null;
  private logTick: ReturnType<typeof setTimeout> | null = null;
  private timers: ReturnType<typeof setInterval>[] = [];
  private settle: ReturnType<typeof setTimeout> | null = null;
  private lastAsk = 0;
  private inflight: Promise<unknown> | null = null;
  private again = false;

  constructor(private deps: Deps) {}

  /** Adds a tab. It gets the latest news at once, then every change. Returns its goodbye. */
  join(send: Send): () => void {
    this.listeners.add(send);
    if (this.listeners.size === 1) this.start();
    // Replayed after join returns, so a tab that fails during the replay can already leave.
    queueMicrotask(() => {
      if (!this.listeners.has(send)) return;
      if (this.last.builds) send("builds", this.last.builds);
      if (this.last.mac) send("mac", this.last.mac);
    });
    // A tab coming back from the background gets fresh news, unless the last answer is fresh already.
    if (!this.fresh()) this.changed();
    return () => {
      if (this.listeners.delete(send) && this.listeners.size === 0) this.stop();
    };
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
      for (const send of this.listeners) send("log", null);
    }, LOG_MS);
  }

  private watchRunner() {
    if (!this.logWatcher && this.deps.liveLog) {
      try {
        this.logWatcher = watch(this.deps.liveLog, () => this.logChanged());
        this.logWatcher.on("error", () => {
          this.logWatcher?.close();
          this.logWatcher = null;
        });
      } catch {
        // No live log file yet: the next safety check tries again.
      }
    }
    if (this.watcher) return;
    try {
      this.watcher = watch(this.deps.dir, () => this.changed());
      this.watcher.on("error", () => {
        this.watcher?.close();
        this.watcher = null;
      });
    } catch {
      // No runner on this Mac yet: the safety check keeps the page current and tries again.
    }
  }

  private stop() {
    this.watcher?.close();
    this.watcher = null;
    this.logWatcher?.close();
    this.logWatcher = null;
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
    try {
      this.broadcast("mac", await this.deps.readMac());
    } catch {
      // A missed reading is replaced by the next one in a few seconds.
    }
  }

  private broadcast(event: "builds" | "mac", data: unknown) {
    this.last[event] = data;
    for (const send of this.listeners) send(event, data);
  }
}

// One hub per server, kept across hot reloads so an old copy never keeps watching.
const g = globalThis as unknown as { noraveBuildsHub?: Hub };
export const hub = (g.noraveBuildsHub ??= new Hub({ fetchOverview: overview, readMac: macStats, dir: RUNNER_DIR, liveLog: RUNNER_PAGES }));

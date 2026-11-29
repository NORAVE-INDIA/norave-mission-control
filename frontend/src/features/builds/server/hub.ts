import { type FSWatcher, watch } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";

import { ORG, REPOS, RUNNER, ghJson } from "./github";
import { macStats } from "./mac";

/**
 * One shared source of build news for every open Builds tab, so the browser never polls.
 * GitHub is asked only when the Mac's runner writes to its activity folder (a job started,
 * moved on or finished), plus a slow safety check for jobs that run on GitHub's own servers.
 * The Mac's numbers are read every few seconds. Everything runs only while a tab listens.
 */
export type Send = (event: "builds" | "mac", data: unknown) => void;

type GhRun = {
  id: number; name: string; display_title: string; head_branch: string; head_sha: string; event: string;
  status: string; conclusion: string | null; run_started_at: string; updated_at: string; html_url: string;
  actor: { login: string } | null;
};

const RUNNER_DIR = join(homedir(), "actions-runner", "_diag");
const SETTLE_MS = 1_500; // the runner writes many lines at once: wait for a pause
const MIN_GAP_MS = 5_000; // never ask GitHub more often than this, however busy the log is
const SAFETY_MS = 3 * 60_000; // pull requests and the backup run on GitHub, not on the Mac
const MAC_MS = 3_000;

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

class Hub {
  private listeners = new Set<Send>();
  private last: { builds?: unknown; mac?: unknown } = {};
  private watcher: FSWatcher | null = null;
  private timers: ReturnType<typeof setInterval>[] = [];
  private settle: ReturnType<typeof setTimeout> | null = null;
  private lastAsk = 0;
  private asking = false;
  private again = false;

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
    // A tab coming back from the background deserves fresh news, within the GitHub limit.
    this.soon();
    return () => {
      if (this.listeners.delete(send) && this.listeners.size === 0) this.stop();
    };
  }

  private start() {
    this.watchRunner();
    this.timers.push(
      setInterval(() => {
        this.watchRunner(); // the runner may have been set up, or its folder replaced, since
        void this.ask();
      }, SAFETY_MS),
    );
    this.timers.push(setInterval(() => void this.readMac(), MAC_MS));
    void this.readMac();
  }

  private watchRunner() {
    if (this.watcher) return;
    try {
      this.watcher = watch(RUNNER_DIR, () => this.soon());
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
    for (const t of this.timers) clearInterval(t);
    this.timers = [];
    if (this.settle) clearTimeout(this.settle);
    this.settle = null;
  }

  /** Asks GitHub once things have been quiet for a moment, and never twice within the gap. */
  private soon() {
    if (this.settle) clearTimeout(this.settle);
    const wait = Math.max(SETTLE_MS, this.lastAsk + MIN_GAP_MS - Date.now());
    this.settle = setTimeout(() => void this.ask(), wait);
  }

  private async ask() {
    if (this.listeners.size === 0) return;
    if (this.asking) {
      this.again = true; // news arrived mid call: ask once more when it ends
      return;
    }
    this.asking = true;
    this.lastAsk = Date.now();
    try {
      this.broadcast("builds", await overview());
    } catch (err) {
      console.error("[builds]", err instanceof Error ? err.message : err);
    } finally {
      this.asking = false;
      if (this.again) {
        this.again = false;
        this.soon();
      }
    }
  }

  private async readMac() {
    try {
      this.broadcast("mac", await macStats());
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
export const hub = (g.noraveBuildsHub ??= new Hub());

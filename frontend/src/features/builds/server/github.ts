import { execFile } from "node:child_process";
import { promisify } from "node:util";

/**
 * GitHub reads for the local Builds page. Only `next dev` on the owner's Mac uses this (the route
 * refuses everywhere else), and it borrows the GitHub login already saved by `gh`, so no key is
 * stored in Mission Control.
 */
export const ORG = "NORAVE-INDIA";
export const REPOS = { mc: "norave-mission-control", store: "norave-store" } as const;
export type RepoKey = keyof typeof REPOS;
export const RUNNER = "norave-mac";

const run = promisify(execFile);
let cached: { token: string; at: number } | null = null;

async function token(): Promise<string> {
  if (cached && Date.now() - cached.at < 5 * 60_000) return cached.token;
  const fromEnv = process.env.GITHUB_TOKEN?.trim();
  const value = fromEnv || (await run("gh", ["auth", "token"], { timeout: 5000 })).stdout.trim();
  if (!value) throw new Error("no GitHub login on this Mac");
  cached = { token: value, at: Date.now() };
  return value;
}

export async function gh(path: string): Promise<Response> {
  return fetch(`https://api.github.com${path}`, {
    headers: { Authorization: `Bearer ${await token()}`, Accept: "application/vnd.github+json", "X-GitHub-Api-Version": "2022-11-28" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
}

export async function ghJson<T>(path: string): Promise<T> {
  const res = await gh(path);
  if (!res.ok) throw new Error(`GitHub answered ${res.status} for ${path}`);
  return (await res.json()) as T;
}

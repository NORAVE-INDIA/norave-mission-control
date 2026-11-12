import type { Target } from "../lib/target";

/** Query keys for versions and diffs. A change anywhere drops all of them for that thing. */
export const publishKeys = {
  all: (t: Target) => ["publish", t.kind, t.id ?? "site"] as const,
  versions: (t: Target, page: number, size: number) => [...publishKeys.all(t), "versions", page, size] as const,
  diff: (t: Target, from: string, to: string) => [...publishKeys.all(t), "diff", from, to] as const,
};

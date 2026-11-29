import type { Repo } from "./schemas";

export const buildKeys = {
  all: ["builds"] as const,
  lists: () => [...buildKeys.all, "list"] as const,
  details: () => [...buildKeys.all, "detail"] as const,
  detail: (repo: Repo, run: number) => [...buildKeys.details(), repo, run] as const,
  mac: () => [...buildKeys.all, "mac"] as const,
  log: (repo: Repo, job: number) => [...buildKeys.all, "log", repo, job] as const,
};

import { z } from "zod";

const when = z.string().nullable();

export const repoSchema = z.enum(["mc", "store"]);
export type Repo = z.infer<typeof repoSchema>;

export const runSchema = z.object({
  repo: repoSchema,
  id: z.number(),
  workflow: z.string(),
  title: z.string(),
  branch: z.string(),
  sha: z.string(),
  event: z.string(),
  actor: z.string().nullable(),
  status: z.string(),
  conclusion: z.string().nullable(),
  startedAt: z.string(),
  updatedAt: z.string(),
  url: z.string(),
  attempt: z.number().optional(),
});
export type Run = z.infer<typeof runSchema>;

export const overviewSchema = z.object({
  runner: z.object({ name: z.string(), online: z.boolean(), busy: z.boolean(), total: z.number().optional(), building: z.number().optional() }).nullable(),
  runs: z.array(runSchema),
  // The jobs of each build still going, keyed "repo-id": pushed with every update so the page never asks again.
  jobs: z.record(z.string(), z.lazy(() => z.array(jobSchema))).optional(),
});
export type Overview = z.infer<typeof overviewSchema>;

export const stepSchema = z.object({ number: z.number(), name: z.string(), status: z.string(), conclusion: z.string().nullable(), startedAt: when, completedAt: when });
export type Step = z.infer<typeof stepSchema>;

export const jobSchema = z.object({
  id: z.number(),
  name: z.string(),
  status: z.string(),
  conclusion: z.string().nullable(),
  runner: z.string().nullable(),
  startedAt: when,
  completedAt: when,
  url: z.string(),
  steps: z.array(stepSchema),
});
export type Job = z.infer<typeof jobSchema>;
export const jobsSchema = z.object({ jobs: z.array(jobSchema) });

const partSchema = z.object({ text: z.string(), tone: z.enum(["green", "red", "yellow", "accent", "dim", "badge"]).optional(), bold: z.boolean().optional() });
const lineSchema = z.object({ text: z.string(), kind: z.enum(["plain", "command", "error", "warning", "notice", "section"]), parts: z.array(partSchema).optional() });
export const logSchema = z.object({
  ready: z.boolean(),
  live: z.boolean().optional(),
  steps: z.array(z.object({ title: z.string(), lines: z.array(lineSchema), errors: z.number() })),
  notes: z.array(z.object({ level: z.string(), message: z.string() })),
});
export type JobLog = z.infer<typeof logSchema>;

export const macSchema = z.object({
  cpu: z.number(),
  cores: z.number(),
  memoryUsed: z.number().nullable(),
  memoryTotal: z.number(),
  diskFree: z.number(),
  diskTotal: z.number(),
});
export type MacStats = z.infer<typeof macSchema>;

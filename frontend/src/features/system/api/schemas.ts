import { z } from "zod";

export const systemStatusSchema = z.object({
  service: z.string(),
  version: z.string(),
  env: z.enum(["development", "staging", "production"]),
  go_version: z.string(),
  started_at: z.string(),
  uptime_s: z.number(),
  database: z.enum(["ok", "unreachable", "not_configured"]),
  database_ms: z.number(),
});

export type SystemStatus = z.infer<typeof systemStatusSchema>;

export const healthSchema = z.object({ status: z.literal("ok"), version: z.string(), uptime_s: z.number() });

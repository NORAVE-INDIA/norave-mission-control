import { z } from "zod";

export const auditItemSchema = z.object({
  id: z.union([z.string(), z.number()]).transform(String),
  created_at: z.string(),
  actor_label: z.string(),
  action: z.string(),
  entity: z.string(),
  entity_id: z.string().nullish(),
  before: z.unknown(),
  after: z.unknown(),
  ip: z.string().nullish(),
  // The app a change came through (Phase 18), for example "Claude Code"; empty for the screens.
  via: z.string().nullish(),
});
export type AuditItem = z.infer<typeof auditItemSchema>;

export const auditListSchema = z.object({
  items: z.array(auditItemSchema),
  total: z.number(),
  page: z.number(),
  size: z.number(),
});

import { z } from "zod";

import { roleSchema } from "@/features/auth/api/schemas";

export const STATUSES = ["invited", "active", "disabled"] as const;
export const statusSchema = z.enum(STATUSES);
export type MemberStatus = z.infer<typeof statusSchema>;

export const memberSchema = z.object({
  id: z.string(),
  full_name: z.string(),
  email: z.string(),
  role: roleSchema,
  status: statusSchema,
  two_factor: z.boolean(),
  last_login_at: z.string().nullable(),
  created_at: z.string(),
});
export type Member = z.infer<typeof memberSchema>;

export const teamListSchema = z.object({ items: z.array(memberSchema) });

export const inviteCreatedSchema = z.object({ member: memberSchema, invite_url: z.string(), expires_at: z.string() });
export const inviteRenewedSchema = z.object({ invite_url: z.string(), expires_at: z.string() });
export type InviteLink = { invite_url: string; expires_at: string; full_name: string };

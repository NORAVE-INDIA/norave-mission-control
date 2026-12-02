import { z } from "zod";

/** The answer after saving a profile picture. */
export const avatarSchema = z.object({ avatar_url: z.string().nullable() });
export type Avatar = z.infer<typeof avatarSchema>;

/** A person's new order alert switch (S9a-4d): on now, on by their role unasked, and whether the email has amounts. */
export const orderAlertsSchema = z.object({ on: z.boolean(), default: z.boolean(), money: z.boolean() });
export type OrderAlerts = z.infer<typeof orderAlertsSchema>;

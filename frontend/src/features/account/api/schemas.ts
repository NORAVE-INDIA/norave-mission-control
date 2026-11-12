import { z } from "zod";

/** The answer after saving a profile picture. */
export const avatarSchema = z.object({ avatar_url: z.string().nullable() });
export type Avatar = z.infer<typeof avatarSchema>;

import { z } from "zod";

/**
 * Server only settings, read once. Never import this from a client component:
 * these values are not inlined into the browser bundle.
 */
const schema = z.object({
  API_URL_INTERNAL: z.url().default("http://localhost:8200"),
  // Sent to the Mission Control API so its origin lock lets the server in.
  ORIGIN_SECRET: z.string().optional(),
});

export const serverEnv = schema.parse({
  API_URL_INTERNAL: process.env.API_URL_INTERNAL || undefined,
  ORIGIN_SECRET: process.env.ORIGIN_SECRET || undefined,
});

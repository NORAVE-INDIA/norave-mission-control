import { z } from "zod";

/**
 * Browser visible settings (inlined at build). Server only values never go here.
 * NEXT_PUBLIC_API_URL "same-origin" means the API answers on this website's own
 * address (our Cloudflare Worker sends /v1 and /healthz to it), which keeps
 * login cookies first party.
 */
const schema = z.object({
  NEXT_PUBLIC_API_URL: z.union([z.url(), z.literal("same-origin")]).default("http://localhost:8200"),
  NEXT_PUBLIC_STORE_URL: z.url().default("http://localhost:3100"),
});

export const env = schema.parse({
  NEXT_PUBLIC_API_URL: process.env.NEXT_PUBLIC_API_URL || undefined,
  NEXT_PUBLIC_STORE_URL: process.env.NEXT_PUBLIC_STORE_URL || undefined,
});

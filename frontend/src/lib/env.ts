import { z } from "zod";

/** Browser visible settings (inlined at build). Server only values never go here. */
const schema = z.object({
  NEXT_PUBLIC_API_URL: z.url().default("http://localhost:8200"),
  NEXT_PUBLIC_STORE_URL: z.url().default("http://localhost:3100"),
});

export const env = schema.parse({
  NEXT_PUBLIC_API_URL: process.env.NEXT_PUBLIC_API_URL || undefined,
  NEXT_PUBLIC_STORE_URL: process.env.NEXT_PUBLIC_STORE_URL || undefined,
});

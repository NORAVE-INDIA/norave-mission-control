import { z } from "zod";

import type { SearchRow } from "../lib/page-search";

const hitSchema: z.ZodType<SearchRow> = z.lazy(() =>
  z.object({
    id: z.string(),
    title: z.string(),
    subtitle: z.string(),
    href: z.string(),
    children: z.array(hitSchema).nullish().transform((v) => v ?? []),
  }),
);

/** The search bar's records, one group per kind the person may see (GET /v1/search). */
export const searchSchema = z.object({
  groups: z.array(z.object({ kind: z.string(), label: z.string(), hits: z.array(hitSchema) })),
  // A list the person may see could not be read in time, so "nothing matches" would not be true.
  incomplete: z.boolean().default(false),
});
export type SearchGroups = z.infer<typeof searchSchema>["groups"];

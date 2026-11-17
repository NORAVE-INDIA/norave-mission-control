import { z } from "zod";

/** One Vault item as the list shows it. The saved value is never part of this. */
export const vaultItemSchema = z.object({
  id: z.string(),
  name: z.string(),
  category: z.string(),
  hint: z.string().nullish(),
  has_notes: z.boolean(),
  updated_at: z.string(),
  updated_by_name: z.string().nullish(),
  last_revealed_at: z.string().nullish(),
  last_revealed_by_name: z.string().nullish(),
});
export type VaultItem = z.infer<typeof vaultItemSchema>;

export const vaultListSchema = z.object({ items: z.array(vaultItemSchema), categories: z.array(z.string()) });

/** What a reveal sends back. Lives in a component's own state only, never in the query cache. */
export const revealSchema = z.object({ value: z.string(), notes: z.string().nullish() });
export type Revealed = z.infer<typeof revealSchema>;

export const MAX_VALUE_BYTES = 8 * 1024;
export const DEFAULT_CATEGORY = "General";

const byteLength = (s: string) => new TextEncoder().encode(s).length;

const name = z.string().trim().min(1, "Enter a name.").max(120, "Keep the name under 120 characters.");
const category = z.string().trim().min(1, "Enter a category.").max(60, "Keep the category under 60 characters.");
const value = z.string().refine((v) => byteLength(v) <= MAX_VALUE_BYTES, "That is too long. The most is 8 KB.");
const notes = z.string().refine((v) => byteLength(v) <= MAX_VALUE_BYTES, "That is too long. The most is 8 KB.");

/** Adding an item needs a value. */
export const createFormSchema = z.object({ name, category, value: value.min(1, "Enter the value to keep safe."), notes, removeNotes: z.boolean().optional() });
/** Editing may leave the value and notes empty, which keeps what is saved. */
export const editFormSchema = z.object({ name, category, value, notes, removeNotes: z.boolean().optional() });
export type VaultFormValues = z.infer<typeof createFormSchema>;

import { describe, expect, it } from "vitest";

import { MAX_VALUE_BYTES, createFormSchema, editFormSchema, vaultListSchema } from "./schemas";

describe("vault schemas", () => {
  it("reads the list and drops anything unexpected, so a stray value can never reach the screen", () => {
    const out = vaultListSchema.parse({
      items: [{ id: "1", name: "Key", category: "API", hint: "abcd", has_notes: true, updated_at: "2026-11-12T10:00:00Z", value: "LEAK" }],
      categories: ["API"],
    });
    expect(JSON.stringify(out)).not.toContain("LEAK");
  });
  it("needs a value to add but not to edit", () => {
    const base = { name: "Key", category: "General", notes: "" };
    expect(createFormSchema.safeParse({ ...base, value: "" }).success).toBe(false);
    expect(editFormSchema.safeParse({ ...base, value: "" }).success).toBe(true);
  });
  it("refuses a value over 8 KB", () => {
    const base = { name: "Key", category: "General", notes: "" };
    expect(createFormSchema.safeParse({ ...base, value: "x".repeat(MAX_VALUE_BYTES) }).success).toBe(true);
    expect(createFormSchema.safeParse({ ...base, value: "x".repeat(MAX_VALUE_BYTES + 1) }).success).toBe(false);
  });
});

import { describe, expect, it } from "vitest";

import type { VaultItem } from "../api/schemas";
import { groupByCategory } from "./group";

const item = (id: string, category: string): VaultItem => ({ id, name: id, category, has_notes: false, updated_at: "2026-11-12T10:00:00Z" });

describe("groupByCategory", () => {
  it("groups by category, A to Z, keeping the order inside each group", () => {
    const groups = groupByCategory([item("b1", "Banking"), item("a1", "API keys"), item("b2", "Banking"), item("g1", "General")]);
    expect(groups.map((g) => g.category)).toEqual(["API keys", "Banking", "General"]);
    expect(groups[1].items.map((i) => i.id)).toEqual(["b1", "b2"]);
  });
  it("has no groups for no items", () => {
    expect(groupByCategory([])).toEqual([]);
  });
});

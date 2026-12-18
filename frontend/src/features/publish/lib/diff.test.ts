import { describe, expect, it } from "vitest";

import type { DiffChange } from "../api/schemas";
import { imageChanges, listChanges, shortText, textOf } from "./diff";
import { allowedAsks, canPublishNow } from "./facts";
import { toggleVersion } from "./select";
import { basePath } from "./target";

const a = (id: string) => ({ asset_id: id });

describe("diff text", () => {
  it("writes any value as text", () => {
    expect(textOf(null)).toBe("");
    expect(textOf(5)).toBe("5");
    expect(textOf("x")).toBe("x");
  });
  it("cuts at a space and adds three dots", () => {
    expect(shortText("short", 10)).toBe("short");
    expect(shortText("one two three four", 14)).toBe("one two three...");
  });
});

describe("imageChanges", () => {
  const change = (before: unknown, after: unknown): DiffChange => ({ field: "images", label: "Images", kind: "image", before, after });
  it("finds added, removed and moved from the two lists", () => {
    const r = imageChanges(change([a("1"), a("2"), a("3")], [a("3"), a("1"), a("4")]));
    expect(r.added.map((i) => i.asset_id)).toEqual(["4"]);
    expect(r.removed.map((i) => i.asset_id)).toEqual(["2"]);
    expect(r.moved.map((i) => i.asset_id)).toEqual(["3", "1"]);
  });
  it("uses the server's own lists when it sends them", () => {
    expect(imageChanges({ ...change([], []), images: { added: [a("9")] } }).added).toHaveLength(1);
  });
  it("ignores odd input", () => {
    expect(imageChanges(change("x", null))).toEqual({ added: [], removed: [], moved: [] });
  });
});

describe("what can be asked", () => {
  const f = (status: string, hasChanges = false, deleted = false) => ({ status, hasChanges, deleted, publishedVersion: 1 });
  it("draft: publish, archive, history", () => {
    expect(allowedAsks(f("draft"))).toEqual(["archive", "history"]);
    expect(canPublishNow(f("draft"))).toBe(true);
  });
  it("live: unpublish and archive, discard only with changes", () => {
    expect(allowedAsks(f("active"))).toEqual(["unpublish", "archive", "history"]);
    expect(allowedAsks(f("active", true))).toEqual(["unpublish", "archive", "discard", "history"]);
    expect(canPublishNow(f("active"))).toBe(false);
    expect(canPublishNow(f("active", true))).toBe(true);
  });
  it("archived: only unarchive and history, never publish", () => {
    expect(allowedAsks(f("archived"))).toEqual(["unarchive", "history"]);
    expect(canPublishNow(f("archived"))).toBe(false);
  });
  it("in the trash: nothing", () => {
    expect(allowedAsks(f("draft", false, true))).toEqual([]);
    expect(canPublishNow(f("draft", false, true))).toBe(false);
  });
});

describe("version picks", () => {
  it("keeps two at most, dropping the oldest pick, and un-picks on a second click", () => {
    expect(toggleVersion([], 3)).toEqual([3]);
    expect(toggleVersion([3], 2)).toEqual([3, 2]);
    expect(toggleVersion([3, 2], 1)).toEqual([2, 1]);
    expect(toggleVersion([3, 2], 3)).toEqual([2]);
  });
});

describe("addresses", () => {
  it("builds the three base paths", () => {
    expect(basePath({ kind: "product", id: "a b" })).toBe("/v1/products/a%20b");
    expect(basePath({ kind: "collection", id: "c" })).toBe("/v1/collections/c");
    expect(basePath({ kind: "site" })).toBe("/v1/site");
  });

  it("listChanges finds what a list gained and lost, counting repeats", () => {
    expect(listChanges(["a", "b", "c"], ["a", "b", "c", "d"])).toEqual({ added: ["d"], removed: [] });
    expect(listChanges(["a", "b"], ["b"])).toEqual({ added: [], removed: ["a"] });
    expect(listChanges(["a", "a"], ["a"])).toEqual({ added: [], removed: ["a"] });
    expect(listChanges(["a", "b"], ["b", "a"])).toEqual({ added: [], removed: [] });
    expect(listChanges(null, ["x"])).toEqual({ added: ["x"], removed: [] });
    expect(listChanges("a\nb", "a\nb\nc")).toEqual({ added: ["c"], removed: [] });
  });
});

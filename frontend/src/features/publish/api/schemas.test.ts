import { describe, expect, it } from "vitest";

import { ApiError } from "@/lib/api/client";

import { diffSchema, readinessFromError, versionListSchema } from "./schemas";

const item = { code: "NO_HSN", message: "Add the HSN code.", section: "legal", level: "required" };

describe("publish schemas", () => {
  it("reads the NOT_READY list from fields.items, as a list or as text", () => {
    expect(readinessFromError(new ApiError(422, "NOT_READY", "x", undefined, undefined, undefined, [item]))).toHaveLength(1);
    expect(readinessFromError(new ApiError(422, "NOT_READY", "x", undefined, undefined, undefined, JSON.stringify([item])))).toHaveLength(1);
  });
  it("gives an empty list for other errors and for a broken list", () => {
    expect(readinessFromError(new ApiError(409, "STALE_VERSION", "x"))).toEqual([]);
    expect(readinessFromError(new ApiError(422, "NOT_READY", "x", undefined, undefined, undefined, [{ nope: 1 }]))).toEqual([]);
    expect(readinessFromError(new Error("x"))).toEqual([]);
  });
  it("rejects malformed answers", () => {
    expect(versionListSchema.safeParse({ items: [{ version: "1" }], total: 1 }).success).toBe(false);
    expect(diffSchema.safeParse({ from_label: "a", to_label: "b", changes: [{ field: "x", label: "X", kind: "color" }] }).success).toBe(false);
    expect(versionListSchema.safeParse({ items: [{ version: 1, action: "publish", published_by_name: "Simran", created_at: "2026-11-12T10:00:00Z" }], total: 1 }).success).toBe(true);
    expect(diffSchema.parse({ from_label: "Live", to_label: "Draft", changes: [] }).unchanged_count).toBe(0);
  });
});

describe("real Go payloads", () => {
  it("reads the site version list, which has no action", () => {
    const r = versionListSchema.safeParse({ items: [{ version: 2, status: "published", note: "", published_by_name: "Simran", published_at: "2026-11-12T10:00:00Z", created_at: "2026-11-12T10:00:00Z", action: "publish", restored_from: null, is_live: true }], total: 1 });
    expect(r.success).toBe(true);
  });
  it("keeps the nested images of a diff", () => {
    const r = diffSchema.parse({ from_label: "Live", to_label: "Your changes", unchanged_count: 0, changes: [{ field: "images", label: "Photographs", kind: "image", before: ["a"], after: ["b"], images: { added: [{ asset_id: "b", alt_text: "", thumb_url: "https://x/b.webp" }], removed: [], moved: [] } }] });
    expect(r.changes[0].images?.added?.[0].thumb_url).toBe("https://x/b.webp");
  });
});

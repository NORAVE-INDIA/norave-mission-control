import { describe, expect, it } from "vitest";

import { collectionSchema } from "../api/collection-schemas";
import { collectionDirty, collectionFormSchema, toCollectionForm, toCollectionPatch } from "./collection-form";

const c = collectionSchema.parse({ id: "c1", name: "Hats", slug: "hats", status: "draft", version: 2 });

describe("collection form", () => {
  it("reads empty text for missing fields", () => {
    expect(toCollectionForm(c)).toEqual({ name: "Hats", slug: "hats", description: "", seo_title: "", seo_description: "" });
  });
  it("patches only what changed and clears SEO with null", () => {
    const saved = toCollectionForm({ ...c, seo_title: "Old" });
    expect(toCollectionPatch({ ...saved, name: "Felt hats", seo_title: "" }, saved)).toEqual({ name: "Felt hats", seo_title: null });
  });
  it("is dirty only for real changes", () => {
    const saved = toCollectionForm(c);
    expect(collectionDirty({ ...saved, name: "Hats " }, saved)).toBe(false);
    expect(collectionDirty({ ...saved, slug: "caps" }, saved)).toBe(true);
  });
  it("holds the limits", () => {
    const base = toCollectionForm(c);
    expect(collectionFormSchema.safeParse({ ...base, name: "x".repeat(101) }).success).toBe(false);
    expect(collectionFormSchema.safeParse({ ...base, seo_title: "x".repeat(71) }).success).toBe(false);
    expect(collectionFormSchema.safeParse({ ...base, slug: "Bad Slug" }).success).toBe(false);
    expect(collectionFormSchema.safeParse(base).success).toBe(true);
  });
});

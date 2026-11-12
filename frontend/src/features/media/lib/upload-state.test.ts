import { describe, expect, it } from "vitest";

import { canSave, summarise, uploadReducer, type UploadItem } from "./upload-state";

const item = (key: string, over: Partial<UploadItem> = {}): UploadItem => ({
  key,
  name: `${key}.jpg`,
  size: 1000,
  previewUrl: "blob:x",
  status: "uploading",
  progress: 0,
  alt: "",
  error: null,
  assetId: null,
  ...over,
});

describe("uploadReducer", () => {
  it("walks a file from upload to done", () => {
    let s = uploadReducer([], { type: "add", items: [item("a")] });
    s = uploadReducer(s, { type: "progress", key: "a", progress: 0.4 });
    expect(s[0].progress).toBe(0.4);
    s = uploadReducer(s, { type: "uploaded", key: "a", assetId: "id-1" });
    expect(s[0]).toMatchObject({ status: "ready", progress: 1, assetId: "id-1" });
    s = uploadReducer(s, { type: "alt", key: "a", alt: "A felt hat" });
    s = uploadReducer(s, { type: "processing", key: "a" });
    expect(s[0].status).toBe("processing");
    s = uploadReducer(s, { type: "done", key: "a" });
    expect(s[0].status).toBe("done");
  });
  it("keeps the reason a file failed", () => {
    const s = uploadReducer([item("a")], { type: "failed", key: "a", error: "Images can be at most 15 MB." });
    expect(s[0]).toMatchObject({ status: "failed", error: "Images can be at most 15 MB." });
  });
  it("removes one file or all", () => {
    const two = [item("a"), item("b")];
    expect(uploadReducer(two, { type: "remove", key: "a" }).map((i) => i.key)).toEqual(["b"]);
    expect(uploadReducer(two, { type: "clear" })).toEqual([]);
  });
});

describe("canSave and summarise", () => {
  it("needs an uploaded file with a description of 1 to 250 characters", () => {
    expect(canSave(item("a", { status: "ready", alt: "Hat" }))).toBe(true);
    expect(canSave(item("a", { status: "ready", alt: "   " }))).toBe(false);
    expect(canSave(item("a", { status: "uploading", alt: "Hat" }))).toBe(false);
    expect(canSave(item("a", { status: "ready", alt: "x".repeat(251) }))).toBe(false);
    expect(canSave(item("a", { status: "failed", alt: "Hat" }))).toBe(false);
  });
  it("counts each state and says when nothing is moving", () => {
    const s = summarise([
      item("a", { status: "ready", alt: "Hat" }),
      item("b", { status: "ready" }),
      item("c", { status: "failed" }),
      item("d", { status: "done" }),
    ]);
    expect(s).toMatchObject({ total: 4, ready: 2, needAlt: 1, failed: 1, done: 1, settled: true });
    expect(summarise([item("a")]).settled).toBe(false);
    expect(summarise([item("a", { status: "processing" })]).settled).toBe(false);
  });
});

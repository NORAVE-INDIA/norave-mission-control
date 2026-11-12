import { describe, expect, it } from "vitest";

import { MAX_BYTES, MSG_EMPTY, MSG_HEIC, MSG_SIZE, MSG_TYPE, checkFile, formatBytes, imageCount, typeLabel } from "./files";

const file = (name: string, type: string, size = 1000) => ({ name, type, size });

describe("checkFile", () => {
  it.each([
    ["photo.jpg", "image/jpeg"],
    ["photo.png", "image/png"],
    ["photo.webp", "image/webp"],
    ["PHOTO.JPG", "IMAGE/JPEG"],
  ])("accepts %s", (name, type) => {
    expect(checkFile(file(name, type))).toBeNull();
  });

  it.each([
    ["logo.svg", "image/svg+xml"],
    ["page.html", "text/html"],
    ["anim.gif", "image/gif"],
    ["doc.pdf", "application/pdf"],
    ["virus.exe", "application/x-msdownload"],
    ["unknown", ""],
  ])("refuses %s with the type message", (name, type) => {
    expect(checkFile(file(name, type))).toBe(MSG_TYPE);
  });

  it("refuses HEIC by type or by name, with its own message", () => {
    expect(checkFile(file("IMG_1.HEIC", "image/heic"))).toBe(MSG_HEIC);
    expect(checkFile(file("IMG_2.heif", ""))).toBe(MSG_HEIC);
  });

  it("allows exactly 15 MB and refuses one byte more", () => {
    expect(checkFile(file("a.jpg", "image/jpeg", MAX_BYTES))).toBeNull();
    expect(checkFile(file("a.jpg", "image/jpeg", MAX_BYTES + 1))).toBe(MSG_SIZE);
    expect(MAX_BYTES).toBe(15_728_640);
  });

  it("refuses an empty file", () => {
    expect(checkFile(file("a.jpg", "image/jpeg", 0))).toBe(MSG_EMPTY);
  });

  it("judges the type before the size", () => {
    expect(checkFile(file("a.gif", "image/gif", MAX_BYTES * 2))).toBe(MSG_TYPE);
  });

  it("uses plain words and no dashes in every message", () => {
    for (const m of [MSG_TYPE, MSG_HEIC, MSG_SIZE, MSG_EMPTY]) expect(m).not.toMatch(/--|—/);
  });
});

describe("formatting", () => {
  it("writes sizes the short way", () => {
    expect(formatBytes(500)).toBe("500 B");
    expect(formatBytes(340 * 1024)).toBe("340 KB");
    expect(formatBytes(2.4 * 1024 * 1024)).toBe("2.4 MB");
    expect(formatBytes(14.6 * 1024 * 1024)).toBe("15 MB");
  });
  it("names types", () => {
    expect(typeLabel("image/webp")).toBe("WebP");
    expect(typeLabel(null)).toBe("Unknown");
  });
  it("counts images", () => {
    expect(imageCount(1)).toBe("1 image");
    expect(imageCount(3)).toBe("3 images");
  });
});

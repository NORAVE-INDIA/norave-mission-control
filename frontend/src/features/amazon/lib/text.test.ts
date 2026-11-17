import { describe, expect, it } from "vitest";

import { sizesText, sourceText } from "./text";

describe("Amazon text", () => {
  it("counts sizes in words", () => {
    expect(sizesText(0, 0)).toBe("All sizes match");
    expect(sizesText(1, 0)).toBe("1 size differs");
    expect(sizesText(2, 1)).toBe("2 sizes differ, 1 size not on Amazon");
  });
  it("names the source", () => {
    expect(sourceText({ source: "api", file_name: null })).toBe("Read from Amazon");
    expect(sourceText({ source: "report", file_name: "listings.txt" })).toBe("Report listings.txt");
    expect(sourceText({ source: "report", file_name: "All Listings Report.txt" }, true)).toBe("report All Listings Report.txt");
  });
});

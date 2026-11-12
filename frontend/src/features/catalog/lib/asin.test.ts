import { describe, expect, it } from "vitest";

import { amazonUrl, parseAsin } from "./asin";

describe("parseAsin", () => {
  it("reads a plain code and upper cases it", () => {
    expect(parseAsin("B0ABC12345")).toBe("B0ABC12345");
    expect(parseAsin(" b0abc12345 ")).toBe("B0ABC12345");
  });
  it("reads a full amazon.in link, with query and product name", () => {
    expect(parseAsin("https://www.amazon.in/dp/B0ABC12345?ref=x&th=1")).toBe("B0ABC12345");
    expect(parseAsin("https://amazon.in/Norave-Felt-Hat/dp/b0abc12345/ref=sr_1_1")).toBe("B0ABC12345");
    expect(parseAsin("amazon.in/dp/B0ABC12345")).toBe("B0ABC12345");
  });
  it("refuses anything else", () => {
    expect(parseAsin("B0ABC123")).toBeNull();
    expect(parseAsin("B0ABC1234567")).toBeNull();
    expect(parseAsin("B0ABC-2345")).toBeNull();
    expect(parseAsin("https://www.amazon.com/dp/B0ABC12345")).toBeNull();
    expect(parseAsin("")).toBeNull();
  });
  it("builds the link", () => {
    expect(amazonUrl("B0ABC12345")).toBe("https://www.amazon.in/dp/B0ABC12345");
  });
});

import { describe, expect, it } from "vitest";

import { createHandheldReader, currentScanTarget, pushScanTarget, typingInBox } from "./handheld";

function type(text: string, start: number, gap: number, enterGap = gap) {
  const r = createHandheldReader();
  let at = start;
  let out: string | null = null;
  for (const k of text) {
    at += gap;
    out = r.key(k, at);
  }
  return out ?? r.key("Enter", at + enterGap);
}

describe("handheld scanner", () => {
  it("reads a fast burst of digits ended by Enter", () => {
    expect(type("2000000000017", 1000, 8)).toBe("2000000000017");
  });

  it("allows a short pause before Enter", () => {
    expect(type("2000000000017", 1000, 8, 90)).toBe("2000000000017");
  });

  it("never counts a person typing digits", () => {
    expect(type("2000000000017", 1000, 120)).toBeNull();
  });

  it("refuses too few or too many digits", () => {
    expect(type("1234567", 0, 5)).toBeNull();
    expect(type("123456789012345", 0, 5)).toBeNull();
  });

  it("starts over after a slow key, so only the fast part counts", () => {
    const r = createHandheldReader();
    r.key("9", 0);
    let at = 500;
    for (const k of "2000000000017") r.key(k, (at += 5));
    expect(r.key("Enter", at + 5)).toBe("2000000000017");
  });

  it("starts over on a letter", () => {
    const r = createHandheldReader();
    let at = 0;
    for (const k of "200000a0000017") r.key(k, (at += 5));
    expect(r.key("Enter", at + 5)).toBeNull();
  });

  it("reads a printed invoice's number, with the Shift its capitals need", () => {
    const r = createHandheldReader();
    let at = 0;
    for (const k of "NRV/26-27/00001") {
      if (/[A-Z]/.test(k)) r.key("Shift", (at += 2));
      r.key(k, (at += 5));
    }
    expect(r.key("Enter", at + 5)).toBe("NRV/26-27/00001");
    expect(type("nrv/26-27/00001", 0, 5)).toBe("NRV/26-27/00001");
    expect(type("NRV/26-27/100000", 0, 5)).toBe("NRV/26-27/100000");
  });

  it("never counts letters that are not an invoice number, or one typed by hand", () => {
    expect(type("ABCDEFGHIJ", 0, 5)).toBeNull();
    expect(type("NRV/26-27/0001", 0, 5)).toBeNull();
    expect(type("NRV/26-27/00001", 0, 120)).toBeNull();
  });

  it("sends a scan to the newest open reader", () => {
    const got: string[] = [];
    const popA = pushScanTarget((c) => got.push(`a${c}`));
    const popB = pushScanTarget((c) => got.push(`b${c}`));
    currentScanTarget()?.("1");
    popB();
    currentScanTarget()?.("2");
    popA();
    expect(currentScanTarget()).toBeNull();
    expect(got).toEqual(["b1", "a2"]);
  });

  it("leaves keys typed into a box to the box", () => {
    expect(typingInBox(document.createElement("input"))).toBe(true);
    expect(typingInBox(document.createElement("button"))).toBe(false);
    expect(typingInBox(null)).toBe(false);
  });
});

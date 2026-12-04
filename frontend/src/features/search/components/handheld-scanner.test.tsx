import { render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { pushScanTarget } from "@/lib/scan/handheld";

import { SEARCH_EVENT } from "../lib/open-search";
import { HandheldScanner } from "./handheld-scanner";

// A handheld scanner types fast; each key here is 5 ms after the last.
function scan(code: string, target: EventTarget = window) {
  let at = 1000;
  for (const key of [...code, "Enter"]) {
    const e = new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true });
    Object.defineProperty(e, "timeStamp", { value: (at += 5) });
    target.dispatchEvent(e);
  }
}

describe("HandheldScanner", () => {
  const asks: unknown[] = [];
  const onAsk = (e: Event) => asks.push((e as CustomEvent).detail);
  window.addEventListener(SEARCH_EVENT, onAsk);
  afterEach(() => {
    asks.length = 0;
    document.body.innerHTML = "";
  });

  it("sends a scan to the scanner that is open", () => {
    render(<HandheldScanner />);
    const got = vi.fn();
    const pop = pushScanTarget(got);
    scan("2000000000015");
    pop();
    expect(got).toHaveBeenCalledWith("2000000000015");
    expect(asks).toEqual([]);
  });

  it("opens search on the code when no scanner is open", () => {
    render(<HandheldScanner />);
    scan("2000000000015");
    expect(asks).toEqual([{ code: "2000000000015" }]);
  });

  it("explains a scan that is not a barcode it reads", () => {
    render(<HandheldScanner />);
    scan("1234567890");
    expect(asks).toEqual([expect.objectContaining({ text: "1234567890" })]);
  });

  it("sends a bad scan to the open scanner, which explains it, and never opens search over it", () => {
    render(<HandheldScanner />);
    const got = vi.fn();
    const pop = pushScanTarget(got);
    scan("9999999999999");
    pop();
    expect(got).toHaveBeenCalledWith("9999999999999");
    expect(asks).toEqual([]);
  });

  it("leaves keys typed into a box to the box", () => {
    render(<HandheldScanner />);
    const box = document.body.appendChild(document.createElement("input"));
    scan("2000000000015", box);
    expect(asks).toEqual([]);
  });
});

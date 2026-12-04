"use client";

import { useEffect } from "react";

import { readBarcode } from "@/lib/barcode";
import { createHandheldReader, currentScanTarget, typingInBox } from "@/lib/scan/handheld";

import { openSearch } from "../lib/open-search";

/**
 * A handheld scanner (USB or Bluetooth) works on every page without opening anything (Phase 1). Its fast digits and
 * Enter go to the scanner that is open (Stock in, Count arrival, Find), or else open the search bar on that product. A
 * printed invoice's number always opens the search bar on that invoice (3c1).
 * Keys typed into a box stay in the box, where the scanner's digits land too.
 */
export function HandheldScanner() {
  useEffect(() => {
    const reader = createHandheldReader();
    const onKey = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey || typingInBox(e.target)) return;
      const digits = reader.key(e.key, e.timeStamp);
      if (!digits) return;
      // The Enter that ends a scan must not also press a button that has focus; the scan is always answered below.
      e.preventDefault();
      e.stopPropagation();
      if (digits.includes("/")) {
        openSearch({ text: digits });
        return;
      }
      const { code } = readBarcode(digits);
      const target = currentScanTarget();
      // An open scanner (packing, Stock in, a count) reads every scan, a bad one too, and says what is wrong itself.
      if (target) {
        target(code || digits);
        return;
      }
      if (!code) {
        openSearch({ text: digits, note: "That scan is not a barcode Mission Control reads. Check the label, or search by name." });
        return;
      }
      openSearch({ code });
    };
    window.addEventListener("keydown", onKey, { capture: true });
    return () => window.removeEventListener("keydown", onKey, { capture: true });
  }, []);
  return null;
}

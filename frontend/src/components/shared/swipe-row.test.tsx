import { render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { SwipeRow } from "./swipe-row";

type Box = { left: number; width: number };

/** Lays the row and its chosen pill out as a phone would: jsdom has no layout of its own. */
function layout(row: Box, pill: Box, scrollWidth = 900) {
  const rect = (b: Box) => ({ left: b.left, right: b.left + b.width, width: b.width, top: 0, bottom: 40, height: 40, x: b.left, y: 0, toJSON: () => b });
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
    return rect(this.hasAttribute("data-swipe-row") ? row : pill) as DOMRect;
  });
  vi.spyOn(HTMLElement.prototype, "scrollWidth", "get").mockReturnValue(scrollWidth);
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(row.width);
  const scrollTo = vi.fn();
  // jsdom has no scrollTo on elements, so the test lends one and takes it back after each case.
  Object.defineProperty(HTMLElement.prototype, "scrollTo", { value: scrollTo, configurable: true, writable: true });
  return scrollTo;
}

function Row({ watch }: { watch: string | null }) {
  return (
    <SwipeRow watch={watch}>
      <button type="button" aria-pressed="true">
        Refunded
      </button>
    </SwipeRow>
  );
}

describe("SwipeRow", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    delete (HTMLElement.prototype as Partial<HTMLElement>).scrollTo;
  });

  it("slides a chosen pill that sits past the edge into the middle of the row", () => {
    const scrollTo = layout({ left: 0, width: 360 }, { left: 700, width: 100 });
    render(<Row watch="refunded" />);
    expect(scrollTo).toHaveBeenCalledWith({ left: 700 - (360 - 100) / 2, behavior: "auto" });
  });

  it("counts a pill under the faded edge as out of view", () => {
    const scrollTo = layout({ left: 0, width: 360 }, { left: 250, width: 100 });
    render(<Row watch="refunded" />);
    expect(scrollTo).toHaveBeenCalled();
  });

  it("never moves the row when the chosen pill is already in full view", () => {
    const scrollTo = layout({ left: 0, width: 360 }, { left: 40, width: 100 });
    render(<Row watch="refunded" />);
    expect(scrollTo).not.toHaveBeenCalled();
  });

  it("leaves the row at its start when nothing is watched", () => {
    const scrollTo = layout({ left: 0, width: 360 }, { left: 700, width: 100 });
    render(<Row watch={null} />);
    expect(scrollTo).not.toHaveBeenCalled();
  });

  it("does nothing when everything already fits", () => {
    const scrollTo = layout({ left: 0, width: 360 }, { left: 700, width: 100 }, 360);
    render(<Row watch="refunded" />);
    expect(scrollTo).not.toHaveBeenCalled();
  });
});

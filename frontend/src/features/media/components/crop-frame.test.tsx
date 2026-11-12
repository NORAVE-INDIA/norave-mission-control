import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { CropFrame } from "./crop-frame";

function setup() {
  const onChange = vi.fn();
  render(
    <CropFrame src="/a.webp" img={{ w: 1000, h: 1000 }} ratio={1} rect={{ x: 0.2, y: 0.2, w: 0.5, h: 0.5 }} onChange={onChange} label="Square crop frame" hintId="hint" />,
  );
  return { onChange, frame: screen.getByRole("group", { name: "Square crop frame" }) };
}

describe("CropFrame keys", () => {
  it("nudges with the arrow keys and resizes with plus", () => {
    const { onChange, frame } = setup();
    fireEvent.keyDown(frame, { key: "ArrowRight" });
    fireEvent.keyDown(frame, { key: "+" });
    expect(onChange).toHaveBeenCalledTimes(2);
  });

  it("takes focus when pressed, so the arrow keys work right after a click", () => {
    const { frame } = setup();
    // jsdom has no pointer capture; the press only needs to focus the frame.
    frame.setPointerCapture = () => {};
    fireEvent.pointerDown(frame, { button: 0, pointerId: 1 });
    expect(document.activeElement).toBe(frame);
  });

  it.each([["ctrlKey"], ["metaKey"], ["altKey"]])("ignores keys while %s is held, so shortcuts keep working", (mod) => {
    const { onChange, frame } = setup();
    for (const key of ["ArrowLeft", "ArrowRight", "+", "=", "-"]) {
      const notPrevented = fireEvent.keyDown(frame, { key, [mod]: true });
      expect(notPrevented).toBe(true);
    }
    expect(onChange).not.toHaveBeenCalled();
  });
});

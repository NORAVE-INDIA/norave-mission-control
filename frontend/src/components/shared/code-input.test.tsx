import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { CodeInput, fillDigits } from "./code-input";

const boxes = () => screen.getAllByRole("textbox") as HTMLInputElement[];
const values = () => boxes().map((b) => b.value);

describe("fillDigits", () => {
  const empty = ["", "", "", "", "", ""];
  it("keeps digits only", () => {
    expect(fillDigits(empty, 0, "12a-3", 6).next.join("")).toBe("123");
  });
  it("lets a full code fill every box from anywhere", () => {
    expect(fillDigits(empty, 3, "123456", 6).next.join("")).toBe("123456");
    expect(fillDigits(empty, 3, "123 456", 6).next.join("")).toBe("123456");
  });
  it("puts a short paste from the focused box onwards, and never past the end", () => {
    expect(fillDigits(empty, 4, "789", 6).next).toEqual(["", "", "", "", "7", "8"]);
  });
  it("moves focus after the last digit", () => {
    expect(fillDigits(empty, 0, "12", 6).focus).toBe(2);
    expect(fillDigits(empty, 0, "123456", 6).focus).toBe(5);
  });
});

describe("CodeInput", () => {
  it("has six boxes with a numeric keyboard and labels", () => {
    render(<CodeInput label="Authentication code" onComplete={() => undefined} />);
    expect(boxes()).toHaveLength(6);
    expect(boxes()[0]).toHaveAttribute("inputmode", "numeric");
    expect(boxes()[0]).toHaveAttribute("autocomplete", "one-time-code");
    expect(screen.getByLabelText("Authentication code, digit 1 of 6")).toBeInTheDocument();
  });

  it("sends the code as soon as the sixth digit is typed, not before", async () => {
    const user = userEvent.setup();
    const onComplete = vi.fn();
    render(<CodeInput label="Code" onComplete={onComplete} autoFocus />);
    await user.keyboard("12345");
    expect(onComplete).not.toHaveBeenCalled();
    await user.keyboard("6");
    expect(onComplete).toHaveBeenCalledOnce();
    expect(onComplete).toHaveBeenCalledWith("123456");
  });

  it("fills every box from a paste and sends it once", async () => {
    const user = userEvent.setup();
    const onComplete = vi.fn();
    render(<CodeInput label="Code" onComplete={onComplete} autoFocus />);
    await user.paste("482915");
    expect(values()).toEqual(["4", "8", "2", "9", "1", "5"]);
    expect(onComplete).toHaveBeenCalledOnce();
    expect(onComplete).toHaveBeenCalledWith("482915");
  });

  it("takes a pasted code with spaces", async () => {
    const user = userEvent.setup();
    const onComplete = vi.fn();
    render(<CodeInput label="Code" onComplete={onComplete} autoFocus />);
    await user.paste("482 915");
    expect(onComplete).toHaveBeenCalledWith("482915");
  });

  it("ignores letters", async () => {
    const user = userEvent.setup();
    const onComplete = vi.fn();
    render(<CodeInput label="Code" onComplete={onComplete} autoFocus />);
    await user.keyboard("ab12");
    expect(values().join("")).toBe("12");
    expect(onComplete).not.toHaveBeenCalled();
  });

  it("backspace on an empty box goes back and clears the one before", async () => {
    const user = userEvent.setup();
    render(<CodeInput label="Code" onComplete={() => undefined} autoFocus />);
    await user.keyboard("123");
    await user.keyboard("{Backspace}");
    expect(values().join("")).toBe("12");
    await user.keyboard("{Backspace}");
    expect(values().join("")).toBe("1");
  });

  it("starts clean again when its key changes, as after a wrong code", async () => {
    const user = userEvent.setup();
    const { rerender } = render(<CodeInput key={0} label="Code" onComplete={() => undefined} autoFocus />);
    await user.keyboard("123456");
    rerender(<CodeInput key={1} label="Code" onComplete={() => undefined} autoFocus />);
    expect(values().join("")).toBe("");
  });

  it("marks the boxes invalid and points at the error", () => {
    render(<CodeInput label="Code" onComplete={() => undefined} invalid describedBy="err" />);
    expect(boxes()[0]).toHaveAttribute("aria-invalid", "true");
    expect(boxes()[0]).toHaveAttribute("aria-describedby", "err");
  });

  it("cannot be typed into while disabled", () => {
    render(<CodeInput label="Code" onComplete={() => undefined} disabled />);
    expect(boxes().every((b) => b.disabled)).toBe(true);
  });
});

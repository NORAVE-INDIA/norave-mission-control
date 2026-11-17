import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { SignaturePad } from "./signature-pad";

// jsdom cannot draw, so the canvas gets a context that accepts every call and a toBlob that returns a PNG.
const png = new Blob(["png"], { type: "image/png" });
const fakeContext = new Proxy({} as Record<string, unknown>, {
  get: (target, key: string) => (key === "measureText" ? () => ({ width: 10 }) : (target[key] ??= vi.fn())),
  set: (target, key: string, value) => {
    target[key] = value;
    return true;
  },
});

function show(over: Partial<React.ComponentProps<typeof SignaturePad>> = {}) {
  const onDone = vi.fn();
  const onCancel = vi.fn();
  render(<SignaturePad name="" busy={false} onDone={onDone} onCancel={onCancel} {...over} />);
  return { onDone, onCancel };
}

beforeEach(() => {
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(fakeContext as unknown as CanvasRenderingContext2D);
  Object.defineProperty(HTMLCanvasElement.prototype, "toBlob", { configurable: true, writable: true, value: (cb: BlobCallback) => cb(png) });
  Object.defineProperty(Element.prototype, "setPointerCapture", { configurable: true, writable: true, value: () => undefined });
});
afterEach(() => vi.restoreAllMocks());

const problem = () => screen.queryByRole("alert")?.textContent;

describe("SignaturePad", () => {
  it("starts on Draw and switches between the three ways to sign", async () => {
    const user = userEvent.setup();
    show();
    expect(screen.getByRole("tab", { name: "Draw" })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("img", { name: /Signature box/ })).toBeInTheDocument();
    await user.click(screen.getByRole("tab", { name: "Type" }));
    expect(screen.getByLabelText("Name to sign with")).toBeInTheDocument();
    expect(screen.queryByRole("img", { name: /Signature box/ })).not.toBeInTheDocument();
    await user.click(screen.getByRole("tab", { name: "Upload" }));
    expect(screen.getByLabelText("Signature picture")).toBeInTheDocument();
    await user.click(screen.getByRole("tab", { name: "Draw" }));
    expect(screen.getByRole("img", { name: /Signature box/ })).toBeInTheDocument();
  });

  it("asks to sign first when the drawing is empty", async () => {
    const user = userEvent.setup();
    const { onDone } = show();
    await user.click(screen.getByRole("button", { name: "Use this signature" }));
    expect(problem()).toBe("Sign in the box first.");
    expect(onDone).not.toHaveBeenCalled();
  });

  it("hands over a PNG once something is drawn, and Undo and Clear need ink", async () => {
    const user = userEvent.setup();
    const { onDone } = show();
    const box = screen.getByRole("img", { name: /Signature box/ });
    expect(screen.getByRole("button", { name: "Undo" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Clear" })).toBeDisabled();
    fireEvent.pointerDown(box, { clientX: 10, clientY: 10 });
    fireEvent.pointerMove(box, { clientX: 20, clientY: 15 });
    fireEvent.pointerUp(box);
    expect(screen.getByRole("button", { name: "Undo" })).toBeEnabled();
    await user.click(screen.getByRole("button", { name: "Use this signature" }));
    await vi.waitFor(() => expect(onDone).toHaveBeenCalledWith(png, "drawn"));
    expect(problem()).toBeUndefined();
  });

  it("Clear brings back the empty message", async () => {
    const user = userEvent.setup();
    const { onDone } = show();
    fireEvent.pointerDown(screen.getByRole("img", { name: /Signature box/ }), { clientX: 5, clientY: 5 });
    await user.click(screen.getByRole("button", { name: "Clear" }));
    await user.click(screen.getByRole("button", { name: "Use this signature" }));
    expect(problem()).toBe("Sign in the box first.");
    expect(onDone).not.toHaveBeenCalled();
  });

  it("asks for a name when the typed signature is empty", async () => {
    const user = userEvent.setup();
    const { onDone } = show();
    await user.click(screen.getByRole("tab", { name: "Type" }));
    await user.click(screen.getByRole("button", { name: "Use this signature" }));
    expect(problem()).toBe("Type the name to sign with.");
    // Spaces only is empty too.
    await user.type(screen.getByLabelText("Name to sign with"), "   ");
    await user.click(screen.getByRole("button", { name: "Use this signature" }));
    expect(problem()).toBe("Type the name to sign with.");
    expect(onDone).not.toHaveBeenCalled();
  });

  it("starts the typed name from the signer's name and hands over a PNG", async () => {
    const user = userEvent.setup();
    const { onDone } = show({ name: "Test Signer" });
    await user.click(screen.getByRole("tab", { name: "Type" }));
    expect(screen.getByLabelText("Name to sign with")).toHaveValue("Test Signer");
    await user.click(screen.getByRole("button", { name: "Use this signature" }));
    await vi.waitFor(() => expect(onDone).toHaveBeenCalledWith(png, "typed"));
  });

  it("asks to choose a file before uploading", async () => {
    const user = userEvent.setup();
    const { onDone } = show();
    await user.click(screen.getByRole("tab", { name: "Upload" }));
    await user.click(screen.getByRole("button", { name: "Use this signature" }));
    expect(problem()).toBe("Choose a see-through PNG of the signature.");
    expect(onDone).not.toHaveBeenCalled();
  });

  it("refuses an upload that is not a PNG", async () => {
    const user = userEvent.setup({ applyAccept: false });
    const { onDone } = show();
    await user.click(screen.getByRole("tab", { name: "Upload" }));
    await user.upload(screen.getByLabelText("Signature picture"), new File(["x"], "sig.jpg", { type: "image/jpeg" }));
    await user.click(screen.getByRole("button", { name: "Use this signature" }));
    expect(problem()).toBe("The signature must be a PNG with a see-through background.");
    expect(onDone).not.toHaveBeenCalled();
  });

  it("hands over a PNG upload as it is", async () => {
    const user = userEvent.setup();
    const { onDone } = show();
    await user.click(screen.getByRole("tab", { name: "Upload" }));
    const file = new File(["x"], "sig.png", { type: "image/png" });
    await user.upload(screen.getByLabelText("Signature picture"), file);
    expect(screen.getByText("sig.png")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Use this signature" }));
    expect(onDone).toHaveBeenCalledWith(file, "uploaded");
  });

  it("clears the message when the tab changes", async () => {
    const user = userEvent.setup();
    show();
    await user.click(screen.getByRole("button", { name: "Use this signature" }));
    expect(problem()).toBe("Sign in the box first.");
    await user.click(screen.getByRole("tab", { name: "Type" }));
    expect(problem()).toBeUndefined();
  });

  it("Cancel calls onCancel", async () => {
    const user = userEvent.setup();
    const { onCancel, onDone } = show();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(onCancel).toHaveBeenCalledTimes(1);
    expect(onDone).not.toHaveBeenCalled();
  });

  it("is locked while saving", () => {
    show({ busy: true });
    expect(screen.getByRole("button", { name: "Saving" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeDisabled();
  });
});

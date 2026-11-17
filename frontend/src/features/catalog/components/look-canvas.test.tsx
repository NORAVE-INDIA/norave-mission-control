import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { LookPin } from "../api/looks";
import { LookCanvas } from "./look-canvas";

const pin = (id: string, name: string, x: number, y: number): LookPin => ({ product_id: id, name, slug: id, status: "active", x, y, price_paise: 149900, mrp_paise: 179900, image_url: null, on_store: true });

function setup(over: Partial<React.ComponentProps<typeof LookCanvas>> = {}) {
  const props = { src: null, alt: "A model", pins: [pin("a", "Ranch Hat", 0.5, 0.4), pin("b", "Leather Belt", 0.85, 0.2)], selected: null, disabled: false, pending: null, onAdd: vi.fn(), onSelect: vi.fn(), onMove: vi.fn(), onRemove: vi.fn(), ...over };
  render(<LookCanvas {...props} />);
  return props;
}

describe("LookCanvas", () => {
  it("numbers the pins and names them for a screen reader", () => {
    setup();
    expect(screen.getByRole("button", { name: /^Pin 1, Ranch Hat/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Pin 2, Leather Belt/ })).toBeInTheDocument();
  });

  it("shows the name and the price of the selected pin only", () => {
    setup({ selected: "a" });
    expect(screen.getByText("Ranch Hat", { selector: "span" })).toBeInTheDocument();
    expect(screen.getByText(/₹1,499/)).toBeInTheDocument();
    expect(screen.getByText("₹1,799")).toBeInTheDocument();
    expect(screen.queryByText("Leather Belt", { selector: "span" })).not.toBeInTheDocument();
  });

  it("an arrow key nudges the selected pin and saves the move", async () => {
    const user = userEvent.setup();
    const props = setup({ selected: "a" });
    screen.getByRole("button", { name: /^Pin 1/ }).focus();
    await user.keyboard("{ArrowRight}");
    expect(props.onMove).toHaveBeenCalledWith([expect.objectContaining({ product_id: "a", x: 0.51, y: 0.4 }), expect.objectContaining({ product_id: "b" })], true);
  });

  it("Shift and an arrow key moves further", async () => {
    const user = userEvent.setup();
    const props = setup();
    screen.getByRole("button", { name: /^Pin 1/ }).focus();
    await user.keyboard("{Shift>}{ArrowDown}{/Shift}");
    expect(props.onMove).toHaveBeenCalledWith([expect.objectContaining({ product_id: "a", x: 0.5, y: 0.45 }), expect.anything()], true);
  });

  it("Delete removes the focused pin", async () => {
    const user = userEvent.setup();
    const props = setup();
    screen.getByRole("button", { name: /^Pin 2/ }).focus();
    await user.keyboard("{Delete}");
    expect(props.onRemove).toHaveBeenCalledWith("b");
  });

  it("a tap on the photo asks to tag a product at that spot", () => {
    const props = setup();
    const photo = screen.getByRole("group");
    photo.getBoundingClientRect = () => ({ left: 0, top: 0, width: 200, height: 400, right: 200, bottom: 400, x: 0, y: 0, toJSON: () => ({}) });
    fireEvent.pointerDown(photo, { clientX: 50, clientY: 100 });
    fireEvent.pointerUp(photo, { clientX: 50, clientY: 100 });
    expect(props.onAdd).toHaveBeenCalledWith({ x: 0.25, y: 0.25 });
  });

  it("a touch that turns into a scroll does not drop a pin", () => {
    const props = setup();
    const photo = screen.getByRole("group");
    photo.getBoundingClientRect = () => ({ left: 0, top: 0, width: 200, height: 400, right: 200, bottom: 400, x: 0, y: 0, toJSON: () => ({}) });
    fireEvent.pointerDown(photo, { clientX: 50, clientY: 100 });
    fireEvent.pointerCancel(photo);
    fireEvent.pointerUp(photo, { clientX: 50, clientY: 100 });
    expect(props.onAdd).not.toHaveBeenCalled();
  });

  it("a press and release on a pin off its centre selects it without moving it", () => {
    const props = setup();
    const photo = screen.getByRole("group");
    photo.getBoundingClientRect = () => ({ left: 0, top: 0, width: 200, height: 400, right: 200, bottom: 400, x: 0, y: 0, toJSON: () => ({}) });
    const hat = screen.getByRole("button", { name: /^Pin 1/ });
    hat.setPointerCapture = vi.fn();
    fireEvent.pointerDown(hat, { clientX: 108, clientY: 168, pointerId: 1 });
    fireEvent.pointerUp(hat, { clientX: 108, clientY: 168, pointerId: 1 });
    expect(props.onSelect).toHaveBeenCalledWith("a");
    expect(props.onMove).not.toHaveBeenCalled();
  });

  it("dragging a pin keeps the spot where it was grabbed under the finger", () => {
    const props = setup();
    const photo = screen.getByRole("group");
    photo.getBoundingClientRect = () => ({ left: 0, top: 0, width: 200, height: 400, right: 200, bottom: 400, x: 0, y: 0, toJSON: () => ({}) });
    const hat = screen.getByRole("button", { name: /^Pin 1/ });
    hat.setPointerCapture = vi.fn();
    // Pin centre is (100, 160); grabbed 8px right of it.
    fireEvent.pointerDown(hat, { clientX: 108, clientY: 160, pointerId: 1 });
    fireEvent.pointerMove(hat, { clientX: 128, clientY: 160, pointerId: 1 });
    fireEvent.pointerUp(hat, { clientX: 128, clientY: 160, pointerId: 1 });
    expect(props.onMove).toHaveBeenLastCalledWith([expect.objectContaining({ product_id: "a", x: 0.6, y: 0.4 }), expect.anything()], true);
  });

  it("a person who cannot edit cannot drop or remove pins", async () => {
    const user = userEvent.setup();
    const props = setup({ disabled: true });
    fireEvent.pointerDown(screen.getByRole("group"), { clientX: 10, clientY: 10 });
    fireEvent.pointerUp(screen.getByRole("group"), { clientX: 10, clientY: 10 });
    screen.getByRole("button", { name: /^Pin 1/ }).focus();
    await user.keyboard("{Delete}{ArrowLeft}");
    expect(props.onAdd).not.toHaveBeenCalled();
    expect(props.onRemove).not.toHaveBeenCalled();
    expect(props.onMove).not.toHaveBeenCalled();
  });
});

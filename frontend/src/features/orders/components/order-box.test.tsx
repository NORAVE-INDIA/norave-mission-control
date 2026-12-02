import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import type { OrderDetail } from "../api/schemas";
import { BoxLine, boxBody, boxText } from "./order-box";

vi.mock("../api/hooks", () => ({ useSetBox: () => ({ mutate: vi.fn(), isPending: false }) }));

const order = (box: OrderDetail["box"]) => ({ id: "o1", box }) as OrderDetail;

describe("the packed box", () => {
  it("reads whole numbers and sends anything else as 0 for the server to refuse on its field", () => {
    expect(boxBody({ weight_g: " 450 ", length_cm: "30", width_cm: "20", height_cm: "10" })).toEqual({ weight_g: 450, length_cm: 30, width_cm: 20, height_cm: 10 });
    expect(boxBody({ weight_g: "", length_cm: "3.5", width_cm: "abc", height_cm: "-2" })).toEqual({ weight_g: 0, length_cm: 0, width_cm: 0, height_cm: 0 });
    expect(boxText({ weight_g: 450, length_cm: 30, width_cm: 20, height_cm: 10 })).toBe("450 g, 30 × 20 × 10 cm");
  });

  it("shows the box to everyone and the change only to the people who pack", () => {
    const box = { weight_g: 450, length_cm: 30, width_cm: 20, height_cm: 10, by: "Ops Person", at: "2026-12-03T05:00:00Z" };
    const { rerender, container } = render(<BoxLine order={order(box)} allowed={false} onDone={() => {}} />);
    expect(screen.getByText(/Box: 450 g, 30 × 20 × 10 cm/)).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
    rerender(<BoxLine order={order(box)} allowed onDone={() => {}} />);
    expect(screen.getByRole("button", { name: "Change the box" })).toBeInTheDocument();
    rerender(<BoxLine order={order(null)} allowed={false} onDone={() => {}} />);
    expect(container).toBeEmptyDOMElement();
    rerender(<BoxLine order={order(null)} allowed onDone={() => {}} />);
    expect(screen.getByRole("button", { name: "Record the box" })).toBeInTheDocument();
  });
});

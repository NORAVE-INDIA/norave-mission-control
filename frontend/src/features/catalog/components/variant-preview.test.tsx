import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";

import { comboKey } from "../lib/sku";
import { VariantPreview, type PreviewRowData } from "./variant-preview";

function Harness({ used = [] as string[], serverError }: { used?: string[]; serverError?: string }) {
  const [rows, setRows] = useState<PreviewRowData[]>([
    { combo: { size: "M", colour: "Tan" }, sku: "NRV-HAT-M-TAN", serverError },
    { combo: { size: "L", colour: "Tan" }, sku: "NRV-HAT-L-TAN" },
  ]);
  return <VariantPreview rows={rows} used={used} disabled={false} onSku={(k, sku) => setRows((r) => r.map((x) => (comboKey(x.combo) === k ? { ...x, sku, serverError: undefined } : x)))} />;
}

describe("VariantPreview", () => {
  it("shows no problem for good SKUs", () => {
    render(<Harness />);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });
  it("checks a SKU live as it is typed, in capitals", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    const box = screen.getByLabelText("SKU for M Tan");
    await user.clear(box);
    expect(screen.getByRole("alert")).toHaveTextContent("Enter a SKU.");
    await user.type(box, "n");
    expect(box).toHaveValue("N");
    expect(screen.getByRole("alert")).toHaveTextContent("capital letters");
    await user.type(box, "rv-hat-l-tan");
    // Both rows now share a SKU, so both say so.
    expect(screen.getAllByRole("alert")).toHaveLength(2);
    for (const a of screen.getAllByRole("alert")) expect(a).toHaveTextContent("Another variant already has this SKU.");
  });
  it("flags a SKU the product already used, archived ones included", () => {
    render(<Harness used={["nrv-hat-m-tan"]} />);
    expect(screen.getByRole("alert")).toHaveTextContent("already has this SKU");
  });
  it("shows a taken SKU the server reported, until it is edited", async () => {
    const user = userEvent.setup();
    render(<Harness serverError="That SKU is already used by another variant. SKUs are never reused." />);
    expect(screen.getByRole("alert")).toHaveTextContent("never reused");
    await user.type(screen.getByLabelText("SKU for M Tan"), "2");
    expect(screen.queryByText(/never reused/)).not.toBeInTheDocument();
  });
});

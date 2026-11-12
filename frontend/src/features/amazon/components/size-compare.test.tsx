import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { AmazonSize } from "../api/schemas";
import { SizeCompare } from "./size-compare";

const SIZE: AmazonSize = {
  variant_id: "v1",
  sku: "CLB-32",
  amazon_sku: "",
  size_label: "32",
  state: "differs",
  lines: [
    { key: "price", label: "Price a shopper pays", counts: true, store: "Rs 1,499", amazon: "Rs 1,449", differs: true },
    { key: "mrp", label: "MRP", counts: true, store: "Rs 1,999", amazon: null, differs: false },
    { key: "title", label: "Title", counts: false, store: "Classic Leather Belt", amazon: "NORAVE Belt", differs: false },
  ],
};

describe("SizeCompare", () => {
  it("shows both sides, marks what differs and says when a side did not say", () => {
    render(<SizeCompare size={SIZE} canEdit={false} onEditSku={vi.fn()} />);
    expect(screen.getByRole("region", { name: "Size 32" })).toBeInTheDocument();
    expect(screen.getByText("Rs 1,499")).toBeInTheDocument();
    expect(screen.getByText("Rs 1,449")).toBeInTheDocument();
    expect(screen.getByText("differs", { exact: false, selector: ".sr-only" })).toBeInTheDocument();
    expect(screen.getByText("Not in this source")).toBeInTheDocument();
    expect(screen.getByText("(shown, not compared)")).toBeInTheDocument();
    expect(screen.getByText(/Amazon SKU same as ours/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Amazon SKU" })).not.toBeInTheDocument();
  });

  it("explains a size Amazon does not have, and lets an editor set its Amazon SKU", async () => {
    const edit = vi.fn();
    render(<SizeCompare size={{ ...SIZE, state: "not_on_amazon", lines: [] }} canEdit onEditSku={edit} />);
    expect(screen.getByText(/Amazon has no listing with the SKU CLB-32/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Amazon SKU" }));
    expect(edit).toHaveBeenCalledWith(expect.objectContaining({ sku: "CLB-32" }));
  });
});

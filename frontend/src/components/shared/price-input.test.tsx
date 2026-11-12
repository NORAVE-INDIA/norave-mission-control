import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";

import { PriceInput } from "./price-input";

function Harness({ start = null }: { start?: number | null }) {
  const [v, setV] = useState<number | null>(start);
  return (
    <>
      <label htmlFor="p">Price</label>
      <PriceInput id="p" value={v} onChange={setV} />
      <p data-testid="paise">{v === null ? "none" : v}</p>
      <button type="button" onClick={() => setV(129950)}>
        Reset
      </button>
    </>
  );
}

describe("PriceInput", () => {
  it("turns typed rupees into paise and shows the price back", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    await user.type(screen.getByLabelText("Price"), "1299.5");
    expect(screen.getByTestId("paise")).toHaveTextContent("129950");
    expect(screen.getByText("Rs 1,299.50")).toBeInTheDocument();
  });

  it("refuses a third decimal and says so", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    await user.type(screen.getByLabelText("Price"), "12.345");
    expect(screen.getByTestId("paise")).toHaveTextContent("none");
    expect(screen.getByRole("alert")).toHaveTextContent("at most two decimals");
    expect(screen.getByLabelText("Price")).toBeInvalid();
  });

  it("follows a value changed from outside", async () => {
    const user = userEvent.setup();
    render(<Harness start={49900} />);
    expect(screen.getByLabelText("Price")).toHaveValue("499");
    await user.click(screen.getByRole("button", { name: "Reset" }));
    expect(screen.getByLabelText("Price")).toHaveValue("1299.50");
  });
});

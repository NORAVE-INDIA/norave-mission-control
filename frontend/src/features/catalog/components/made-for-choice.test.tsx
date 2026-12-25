import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { toFormValues, toPatch } from "../lib/product-form";
import { product } from "../test/fixtures";
import { MadeForChoice } from "./made-for-choice";

function Held({ onChange, disabled }: { onChange?: (v: string) => void; disabled?: boolean }) {
  const [value, setValue] = useState("men");
  return (
    <MadeForChoice
      value={value}
      disabled={disabled}
      onChange={(v) => {
        setValue(v);
        onChange?.(v);
      }}
    />
  );
}

describe("Made for", () => {
  it("starts on Men, and a tap or an arrow key picks another", async () => {
    const user = userEvent.setup();
    const picked = vi.fn();
    render(<Held onChange={picked} />);
    expect(screen.getByRole("radio", { name: "Men" })).toBeChecked();
    await user.click(screen.getByRole("radio", { name: "Women" }));
    expect(screen.getByRole("radio", { name: "Women" })).toBeChecked();
    await user.keyboard("{ArrowRight}");
    expect(picked.mock.calls).toEqual([["women"], ["everyone"]]);
    expect(screen.getByRole("radio", { name: "Everyone" })).toHaveFocus();
  });

  it("shows the choice but takes no tap from a role that only looks", async () => {
    const picked = vi.fn();
    render(<Held onChange={picked} disabled />);
    await userEvent.setup().click(screen.getByRole("radio", { name: "Women" }));
    expect(picked).not.toHaveBeenCalled();
    expect(screen.getByRole("radio", { name: "Men" })).toBeChecked();
  });

  it("travels in the form and the save like every other field, and an older answer without it is Men", () => {
    const base = toFormValues(product());
    expect(base.made_for).toBe("men");
    expect(toPatch({ ...base, made_for: "everyone" }, base)).toEqual({ made_for: "everyone" });
  });
});

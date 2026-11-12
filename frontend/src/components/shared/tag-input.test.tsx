import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";

import { TagInput } from "./tag-input";

function Harness({ start = [] }: { start?: string[] }) {
  const [v, setV] = useState<string[]>(start);
  return (
    <>
      <label htmlFor="t">Sizes</label>
      <TagInput id="t" values={v} onChange={setV} rules={{ max: 4, maxLength: 5 }} noun="size" />
      <p data-testid="out">{v.join("|")}</p>
    </>
  );
}

describe("TagInput", () => {
  it("adds with Enter and with a comma", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    await user.type(screen.getByLabelText("Sizes"), "S{Enter}M,");
    expect(screen.getByTestId("out")).toHaveTextContent("S|M");
  });

  it("splits a paste into several tags", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    await user.click(screen.getByLabelText("Sizes"));
    await user.paste("S, M, L");
    await user.tab();
    expect(screen.getByTestId("out")).toHaveTextContent("S|M|L");
  });

  it("takes the last tag off with Backspace on an empty box", async () => {
    const user = userEvent.setup();
    render(<Harness start={["S", "M"]} />);
    await user.click(screen.getByLabelText("Sizes"));
    await user.keyboard("{Backspace}");
    expect(screen.getByTestId("out")).toHaveTextContent("S");
    expect(screen.getByTestId("out")).not.toHaveTextContent("M");
  });

  it("refuses a repeat with a note and removes with the button", async () => {
    const user = userEvent.setup();
    render(<Harness start={["S"]} />);
    await user.type(screen.getByLabelText("Sizes"), "s{Enter}");
    expect(screen.getByRole("alert")).toHaveTextContent("already there");
    await user.click(screen.getByRole("button", { name: "Remove size S" }));
    expect(screen.getByTestId("out")).toHaveTextContent("");
  });
});

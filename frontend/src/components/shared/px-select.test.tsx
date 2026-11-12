import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { PxSelect, type SelectOption } from "./px-select";

const ITEMS: SelectOption[] = [
  { value: "", label: "Not set" },
  { value: "boots", label: "Boots", description: "Cowboy and Chelsea" },
  { value: "belts", label: "Belts" },
];

function Harness({ onChange }: { onChange: (v: string) => void }) {
  const [value, setValue] = useState("boots");
  return (
    <PxSelect
      label="Category"
      value={value}
      items={ITEMS}
      onChange={(v) => {
        setValue(v);
        onChange(v);
      }}
    />
  );
}

describe("PxSelect", () => {
  it("shows the chosen label, opens a list and picks a row", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Harness onChange={onChange} />);
    const trigger = screen.getByRole("combobox", { name: "Category" });
    expect(trigger).toHaveTextContent("Boots");
    await user.click(trigger);
    expect(await screen.findByRole("option", { name: /Cowboy and Chelsea/ })).toBeInTheDocument();
    await user.click(screen.getByRole("option", { name: "Belts" }));
    expect(onChange).toHaveBeenLastCalledWith("belts");
    expect(trigger).toHaveTextContent("Belts");
  });

  it("an empty value can be picked and comes back as an empty string", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Harness onChange={onChange} />);
    await user.click(screen.getByRole("combobox", { name: "Category" }));
    await user.click(await screen.findByRole("option", { name: "Not set" }));
    expect(onChange).toHaveBeenLastCalledWith("");
  });

  it("shows the placeholder when nothing is chosen, and is a 44 px target on phones", () => {
    render(<PxSelect label="Size" value="" items={ITEMS.slice(1)} placeholder="Pick a size" onChange={() => {}} />);
    const trigger = screen.getByRole("combobox", { name: "Size" });
    expect(trigger).toHaveTextContent("Pick a size");
    expect(trigger.className).toMatch(/h-11/);
  });
});

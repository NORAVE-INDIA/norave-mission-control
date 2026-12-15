import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { SortableList, moveId, moveTo } from "./sortable-list";

type Row = { id: string; name: string };
const ROWS: Row[] = [
  { id: "a", name: "Hats" },
  { id: "b", name: "Belts" },
  { id: "c", name: "Boots" },
];

function Harness({ onReorder = () => {}, disabled = false, pending = false }: { onReorder?: (ids: string[]) => void; disabled?: boolean; pending?: boolean }) {
  const [rows, setRows] = useState(ROWS);
  return (
    <SortableList
      label="Collections"
      items={rows}
      disabled={disabled}
      pending={pending}
      getId={(r) => r.id}
      getLabel={(r) => r.name}
      renderItem={(r) => <span>{r.name}</span>}
      onReorder={(ids) => {
        onReorder(ids);
        setRows(ids.map((id) => rows.find((r) => r.id === id)!));
      }}
    />
  );
}

const names = () => screen.getAllByRole("listitem").map((li) => li.textContent?.trim());

describe("moveId", () => {
  it("swaps with a neighbour and stops at the edges", () => {
    expect(moveId(["a", "b", "c"], 1, -1)).toEqual(["b", "a", "c"]);
    expect(moveId(["a", "b", "c"], 1, 1)).toEqual(["a", "c", "b"]);
    expect(moveId(["a", "b", "c"], 0, -1)).toEqual(["a", "b", "c"]);
    expect(moveId(["a", "b", "c"], 2, 1)).toEqual(["a", "b", "c"]);
  });
});

describe("SortableList", () => {
  it("moves a row down with its button, reports the order and announces it", async () => {
    const user = userEvent.setup();
    const onReorder = vi.fn();
    render(<Harness onReorder={onReorder} />);
    await user.click(screen.getByRole("button", { name: "Move Hats down" }));
    expect(onReorder).toHaveBeenCalledWith(["b", "a", "c"]);
    expect(names()).toEqual(["Belts", "Hats", "Boots"]);
    expect(screen.getByRole("status")).toHaveTextContent("Hats moved to position 2 of 3");
  });

  it("keeps focus on the same button so it can be pressed again from the keyboard", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    const down = screen.getByRole("button", { name: "Move Hats down" });
    down.focus();
    await user.keyboard("{Enter}");
    expect(screen.getByRole("button", { name: "Move Hats down" })).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(names()).toEqual(["Belts", "Boots", "Hats"]);
    // Now last: the down button is disabled, so focus moves to its up button.
    expect(screen.getByRole("button", { name: "Move Hats up" })).toHaveFocus();
  });

  it("disables up on the first row and down on the last", () => {
    render(<Harness />);
    expect(screen.getByRole("button", { name: "Move Hats up" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Move Boots down" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Move Belts up" })).toBeEnabled();
  });

  it("disables every button when disabled", () => {
    render(<Harness disabled />);
    for (const b of screen.getAllByRole("button")) expect(b).toBeDisabled();
  });

  it("during a save keeps the buttons enabled and focused but ignores the clicks", async () => {
    const user = userEvent.setup();
    const onReorder = vi.fn();
    render(<Harness pending onReorder={onReorder} />);
    const down = screen.getByRole("button", { name: "Move Hats down" });
    expect(down).toBeEnabled();
    down.focus();
    await user.keyboard("{Enter}");
    expect(onReorder).not.toHaveBeenCalled();
    expect(down).toHaveFocus();
  });
});

describe("moveTo", () => {
  it("puts the dragged tile in the place of the one under it", () => {
    expect(moveTo(["a", "b", "c", "d"], "a", "c")).toEqual(["b", "c", "a", "d"]);
    expect(moveTo(["a", "b", "c", "d"], "d", "b")).toEqual(["a", "d", "b", "c"]);
    expect(moveTo(["a", "b"], "a", "a")).toEqual(["a", "b"]);
    expect(moveTo(["a", "b"], "a", "z")).toEqual(["a", "b"]);
  });
});

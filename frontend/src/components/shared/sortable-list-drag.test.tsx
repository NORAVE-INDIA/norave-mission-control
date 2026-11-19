import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { DRAG_LIMIT, orderToCommit, SortableList } from "./sortable-list";

// Real dragging needs a browser to measure rows, so the Reorder pieces are stood in for here: the group exposes
// a button that reports a new order, and each item a button that ends the drag.
vi.mock("motion/react", async (importOriginal) => {
  const real = await importOriginal<typeof import("motion/react")>();
  return {
    ...real,
    Reorder: {
      Group: ({ values, onReorder, children, ...rest }: { values: string[]; onReorder: (v: string[]) => void; children: React.ReactNode; as?: string; axis?: string } & React.HTMLAttributes<HTMLUListElement>) => (
        <ul aria-label={rest["aria-label"]} data-reorder-group data-values={values.join(",")}>
          <button type="button" onClick={() => onReorder([values[values.length - 1], ...values.slice(0, -1)])}>
            test reorder
          </button>
          {children}
        </ul>
      ),
      Item: ({ value, children, onDragEnd, dragControls }: { value: string; children: React.ReactNode; onDragEnd?: () => void; dragControls?: unknown; as?: string }) => (
        <li data-reorder-item={value} data-has-controls={dragControls ? "yes" : "no"}>
          {children}
          <button type="button" onClick={onDragEnd}>
            end drag {value}
          </button>
        </li>
      ),
    },
  };
});

type Row = { id: string; name: string };
const make = (n: number): Row[] => Array.from({ length: n }, (_, i) => ({ id: `r${i}`, name: `Row ${i}` }));

function Harness({ count = 3, draggable = true, readOnly = false, disabled = false, pending = false, dragLimit, onReorder = () => {} }: { count?: number; draggable?: boolean; readOnly?: boolean; disabled?: boolean; pending?: boolean; dragLimit?: number; onReorder?: (ids: string[]) => void }) {
  const [rows, setRows] = useState(make(count));
  return (
    <SortableList
      label="Rows"
      items={rows}
      draggable={draggable}
      dragLimit={dragLimit}
      readOnly={readOnly}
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

const order = () => screen.getAllByText(/^Row \d+$/).map((e) => e.textContent);

describe("orderToCommit", () => {
  it("gives the order only when it differs from the saved one", () => {
    expect(orderToCommit(["a", "b"], ["a", "b"])).toBeNull();
    expect(orderToCommit(null, ["a", "b"])).toBeNull();
    expect(orderToCommit(["b", "a"], ["a", "b"])).toEqual(["b", "a"]);
  });
});

describe("a draggable SortableList", () => {
  it("allows dragging only under ten rows", () => {
    expect(DRAG_LIMIT).toBe(10);
    const { unmount } = render(<Harness count={9} />);
    expect(document.querySelector("[data-reorder-group]")).not.toBeNull();
    expect(document.querySelectorAll("[data-drag-handle]")).toHaveLength(9);
    unmount();
    render(<Harness count={10} />);
    expect(document.querySelector("[data-reorder-group]")).toBeNull();
    expect(document.querySelectorAll("[data-drag-handle]")).toHaveLength(0);
  });
  it("lets a list with a small fixed cap raise the limit", () => {
    render(<Harness count={12} dragLimit={13} />);
    expect(document.querySelectorAll("[data-drag-handle]")).toHaveLength(12);
  });
  it("stays a plain list when not asked to drag, read only or disabled", () => {
    for (const props of [{ draggable: false }, { readOnly: true }, { disabled: true }]) {
      const { unmount } = render(<Harness {...props} />);
      expect(document.querySelector("[data-reorder-group]")).toBeNull();
      unmount();
    }
  });
  it("keeps the rows in place during a save and drops a drag that ends then", async () => {
    const user = userEvent.setup();
    const onReorder = vi.fn();
    render(<Harness count={3} pending onReorder={onReorder} />);
    expect(document.querySelector("[data-reorder-group]")).not.toBeNull();
    await user.click(screen.getByRole("button", { name: "test reorder" }));
    fireEvent.click(screen.getByRole("button", { name: "end drag r2" }));
    expect(onReorder).not.toHaveBeenCalled();
  });
  it("keeps the dropped order on screen until the saved order arrives", async () => {
    const user = userEvent.setup();
    const onReorder = vi.fn();
    // The caller has not updated its rows yet, as while a save starts.
    const { rerender } = render(<SortableList label="Rows" items={make(3)} draggable getId={(r) => r.id} getLabel={(r) => r.name} renderItem={(r) => <span>{r.name}</span>} onReorder={onReorder} />);
    await user.click(screen.getByRole("button", { name: "test reorder" }));
    fireEvent.click(screen.getByRole("button", { name: "end drag r2" }));
    expect(onReorder).toHaveBeenCalledWith(["r2", "r0", "r1"]);
    expect(order()).toEqual(["Row 2", "Row 0", "Row 1"]);
    // The save ends without the rows changing (it failed and was put back): the saved order shows again.
    rerender(<SortableList label="Rows" items={make(3)} draggable pending getId={(r) => r.id} getLabel={(r) => r.name} renderItem={(r) => <span>{r.name}</span>} onReorder={onReorder} />);
    rerender(<SortableList label="Rows" items={make(3)} draggable getId={(r) => r.id} getLabel={(r) => r.name} renderItem={(r) => <span>{r.name}</span>} onReorder={onReorder} />);
    expect(order()).toEqual(["Row 0", "Row 1", "Row 2"]);
  });
  it("keeps Move up and Move down on every row", () => {
    render(<Harness count={3} />);
    expect(screen.getAllByRole("button", { name: /^Move Row \d (up|down)$/ })).toHaveLength(6);
  });
  it("hides the handle from screen readers and the tab order", () => {
    render(<Harness count={3} />);
    for (const h of document.querySelectorAll("[data-drag-handle]")) {
      expect(h).toHaveAttribute("aria-hidden", "true");
      expect(h).toHaveAttribute("tabindex", "-1");
    }
  });
  it("shows the new order while dragging but reports it only when the drag ends", async () => {
    const user = userEvent.setup();
    const onReorder = vi.fn();
    render(<Harness count={3} onReorder={onReorder} />);
    await user.click(screen.getByRole("button", { name: "test reorder" }));
    expect(document.querySelector("[data-reorder-group]")).toHaveAttribute("data-values", "r2,r0,r1");
    expect(onReorder).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "end drag r2" }));
    expect(onReorder).toHaveBeenCalledTimes(1);
    expect(onReorder).toHaveBeenCalledWith(["r2", "r0", "r1"]);
    expect(order()).toEqual(["Row 2", "Row 0", "Row 1"]);
  });
  it("reports nothing when a drag ends where it began", () => {
    const onReorder = vi.fn();
    render(<Harness count={3} onReorder={onReorder} />);
    fireEvent.click(screen.getByRole("button", { name: "end drag r1" }));
    expect(onReorder).not.toHaveBeenCalled();
  });
  it("keeps the same rows and the focus on the button when Move is used", async () => {
    const user = userEvent.setup();
    render(<Harness count={3} />);
    const before = document.querySelector('[data-reorder-item="r0"]');
    const down = screen.getByRole("button", { name: "Move Row 0 down" });
    down.focus();
    await user.keyboard("{Enter}");
    expect(order()).toEqual(["Row 1", "Row 0", "Row 2"]);
    expect(document.querySelector('[data-reorder-item="r0"]')).toBe(before);
    expect(screen.getByRole("button", { name: "Move Row 0 down" })).toHaveFocus();
  });
});

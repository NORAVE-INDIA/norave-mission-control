import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { VaultItem } from "../api/schemas";
import { changedFields } from "./vault-form-dialog";
import { VaultRow, changedLine, revealedLine } from "./vault-row";

const base: VaultItem = {
  id: "v1",
  name: "Shiprocket login",
  category: "Logistics",
  hint: "wxyz",
  has_notes: true,
  updated_at: "2026-11-12T15:45:00+05:30",
  updated_by_name: "Simran",
  last_revealed_at: null,
  last_revealed_by_name: null,
};

function row(item: VaultItem, perms = { canReveal: true, canManage: true }) {
  const fns = { onReveal: vi.fn(), onEdit: vi.fn(), onDelete: vi.fn() };
  render(
    <ul>
      <VaultRow item={item} {...perms} {...fns} />
    </ul>,
  );
  return fns;
}

describe("VaultRow", () => {
  it("shows the name, a masked hint and a notes icon, never a value", () => {
    row(base);
    expect(screen.getByText("Shiprocket login")).toBeInTheDocument();
    expect(screen.getByText("•••• wxyz")).toBeInTheDocument();
    expect(screen.getByText("Has notes")).toBeInTheDocument();
    expect(screen.getByText("Never shown")).toBeInTheDocument();
  });
  it("says Hidden for an item with no hint and drops the notes icon", () => {
    row({ ...base, hint: null, has_notes: false });
    expect(screen.getByText("Hidden")).toBeInTheDocument();
    expect(screen.queryByText("Has notes")).not.toBeInTheDocument();
  });
  it("asks to reveal the right item", async () => {
    const fns = row(base);
    await userEvent.click(screen.getByRole("button", { name: "Reveal Shiprocket login" }));
    expect(fns.onReveal).toHaveBeenCalledWith(base);
  });
  it("hides Reveal and the menu from people who may not use them", () => {
    row(base, { canReveal: false, canManage: false });
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });
});

describe("lines", () => {
  it("names who changed it and who looked at it last, in 12 hour time", () => {
    expect(changedLine(base)).toBe("Changed by Simran, 12 Nov 2026, 3:45 PM");
    expect(revealedLine({ last_revealed_at: "2026-11-12T10:05:00+05:30", last_revealed_by_name: "Akash" })).toBe("Last shown to Akash, 12 Nov 2026, 10:05 AM");
    expect(changedLine({ updated_at: base.updated_at })).toBe("Changed 12 Nov 2026, 3:45 PM");
  });
});

describe("changedFields", () => {
  it("sends only what changed, and an empty value or notes keeps what is saved", () => {
    expect(changedFields(base, { name: "Shiprocket login", category: "Logistics", value: "", notes: "", removeNotes: false })).toEqual({});
    expect(changedFields(base, { name: " New name ", category: "Logistics", value: "", notes: "", removeNotes: false })).toEqual({ name: "New name" });
    expect(changedFields(base, { name: "Shiprocket login", category: "Ops", value: "s3cret", notes: "n", removeNotes: false })).toEqual({ category: "Ops", value: "s3cret", notes: "n" });
  });
});

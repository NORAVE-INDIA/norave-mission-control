import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";

import { LabelRow, restoreFor } from "./restore-default";

function Box({ start, onSave }: { start: string; onSave?: (v: string) => void }) {
  const [v, setV] = useState(start);
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        onSave?.(v);
      }}
    >
      <LabelRow htmlFor="f" label="Footer line" restore={{ value: "Thank you.", current: v, onRestore: setV }} />
      <input id="f" value={v} onChange={(e) => setV(e.target.value)} />
    </form>
  );
}

describe("Restore default", () => {
  it("is hidden while the box holds the default", () => {
    render(<Box start=" Thank you. " />);
    expect(screen.queryByRole("button", { name: /restore the default/i })).toBeNull();
  });

  it("asks first, shows the default in full, then fills the box without saving", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn();
    render(<Box start="" onSave={onSave} />);
    await user.click(screen.getByRole("button", { name: "Restore the default Footer line" }));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByText("Put the default back?")).toBeInTheDocument();
    expect(within(dialog).getByText("Thank you.")).toBeInTheDocument();
    expect(screen.getByLabelText("Footer line")).toHaveValue("");
    await user.click(within(dialog).getByRole("button", { name: "Restore default" }));
    expect(screen.getByLabelText("Footer line")).toHaveValue("Thank you.");
    expect(screen.queryByRole("button", { name: /restore the default/i })).toBeNull();
    // The button is gone, so the cursor goes to the box that changed.
    await vi.waitFor(() => expect(screen.getByLabelText("Footer line")).toHaveFocus());
    expect(onSave).not.toHaveBeenCalled();
  });

  it("leaves the words alone when the person cancels", async () => {
    const user = userEvent.setup();
    render(<Box start="My own words" />);
    await user.click(screen.getByRole("button", { name: "Restore the default Footer line" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Cancel" }));
    expect(screen.getByLabelText("Footer line")).toHaveValue("My own words");
  });
  it("builds a field's Restore only where it can be used", () => {
    const set = vi.fn();
    const values = { note: "", line: "Mine" };
    const r = restoreFor({ note: "Thank you.", line: "" }, values, set, { canRestore: true, disabled: false, blankIsDefault: true });
    expect(r("note")).toMatchObject({ value: "Thank you.", current: "", blankIsDefault: true });
    expect(r("line")).toBeUndefined(); // no default words
    expect(restoreFor({ note: "Thank you." }, values, set, { canRestore: false, disabled: false })("note")).toBeUndefined();
    expect(restoreFor(undefined, values, set, { canRestore: true, disabled: false })("note")).toBeUndefined();
    r("note")?.onRestore("Thank you.");
    expect(set).toHaveBeenCalledWith("note", "Thank you.");
  });
});

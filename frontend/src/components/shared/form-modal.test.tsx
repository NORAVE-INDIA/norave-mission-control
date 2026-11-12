import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { FormModal } from "./form-modal";

function setup(props: Partial<React.ComponentProps<typeof FormModal>> = {}) {
  const onSubmit = vi.fn();
  const onOpenChange = vi.fn();
  render(
    <FormModal open onOpenChange={onOpenChange} title="Invite" submitLabel="Create invite" savingLabel="Creating" onSubmit={onSubmit} {...props}>
      <input aria-label="Name" />
    </FormModal>,
  );
  return { onSubmit, onOpenChange };
}

describe("FormModal", () => {
  it("submits with the button", async () => {
    const { onSubmit } = setup();
    await userEvent.setup().click(screen.getByRole("button", { name: "Create invite" }));
    expect(onSubmit).toHaveBeenCalledOnce();
  });
  it("says what it is doing while saving and cannot be submitted twice", async () => {
    const { onSubmit } = setup({ pending: true });
    const button = screen.getByRole("button", { name: "Creating" });
    expect(button).toBeDisabled();
    await userEvent.setup().click(button);
    expect(onSubmit).not.toHaveBeenCalled();
  });
  it("cannot be dismissed while saving", async () => {
    const { onOpenChange } = setup({ pending: true });
    const user = userEvent.setup();
    await user.keyboard("{Escape}");
    expect(onOpenChange).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Close" })).not.toBeInTheDocument();
  });
  it("closes on Escape when idle", async () => {
    const { onOpenChange } = setup();
    await userEvent.setup().keyboard("{Escape}");
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
  it("shows an error that is not about one field", () => {
    setup({ error: "Mission Control needs at least two owners." });
    expect(screen.getByRole("alert")).toHaveTextContent("at least two owners");
  });
});

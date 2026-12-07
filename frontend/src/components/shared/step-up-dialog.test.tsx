import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { StepUpDialog } from "./step-up-dialog";

function setup() {
  const onSubmit = vi.fn();
  render(<StepUpDialog open pending={false} error={null} failures={0} onSubmit={onSubmit} onCancel={() => undefined} />);
  return { onSubmit, user: userEvent.setup() };
}

describe("StepUpDialog", () => {
  it("sends the 6 digit code on its own and keeps Confirm off", async () => {
    const { onSubmit, user } = setup();
    expect(screen.getByRole("button", { name: "Confirm" })).toBeDisabled();
    await user.click(screen.getByLabelText("Authentication code, digit 1 of 6"));
    await user.keyboard("123456");
    expect(onSubmit).toHaveBeenCalledWith({ code: "123456" });
  });
  it("keeps Confirm off in recovery mode while the field is empty or spaces", async () => {
    const { onSubmit, user } = setup();
    await user.click(screen.getByRole("button", { name: "Use a recovery code instead" }));
    const confirm = screen.getByRole("button", { name: "Confirm" });
    expect(confirm).toBeDisabled();
    await user.type(screen.getByLabelText("Recovery code"), "   ");
    expect(confirm).toBeDisabled();
    await user.keyboard("{Enter}");
    expect(onSubmit).not.toHaveBeenCalled();
  });
  it("turns Confirm on once a recovery code is typed and sends it trimmed", async () => {
    const { onSubmit, user } = setup();
    await user.click(screen.getByRole("button", { name: "Use a recovery code instead" }));
    await user.type(screen.getByLabelText("Recovery code"), " abcde-12345 ");
    const confirm = screen.getByRole("button", { name: "Confirm" });
    expect(confirm).toBeEnabled();
    await user.click(confirm);
    expect(onSubmit).toHaveBeenCalledWith({ recovery_code: "abcde-12345" });
  });
  it("asks for the password instead when the login code is off", async () => {
    const onSubmit = vi.fn();
    render(<StepUpDialog open pending={false} error={null} failures={0} withPassword onSubmit={onSubmit} onCancel={() => undefined} />);
    const user = userEvent.setup();
    expect(screen.queryByLabelText("Authentication code, digit 1 of 6")).toBeNull();
    expect(screen.queryByRole("button", { name: "Use a recovery code instead" })).toBeNull();
    const confirm = screen.getByRole("button", { name: "Confirm" });
    expect(confirm).toBeDisabled();
    await user.type(screen.getByLabelText("Password"), "a long password");
    expect(confirm).toBeEnabled();
    await user.click(confirm);
    expect(onSubmit).toHaveBeenCalledWith({ password: "a long password" });
  });
  it("offers Face ID only to someone who has a passkey, and sends that choice", async () => {
    const onSubmit = vi.fn();
    const { rerender } = render(<StepUpDialog open pending={false} error={null} failures={0} onSubmit={onSubmit} onCancel={() => undefined} />);
    expect(screen.queryByRole("button", { name: "Use Face ID" })).toBeNull();
    rerender(<StepUpDialog open pending={false} error={null} failures={0} passkey="Face ID" onSubmit={onSubmit} onCancel={() => undefined} />);
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Use Face ID" }));
    expect(onSubmit).toHaveBeenCalledWith({ passkey: true });
    await user.click(screen.getByRole("button", { name: "Use a recovery code instead" }));
    expect(screen.queryByRole("button", { name: "Use Face ID" })).toBeNull();
  });
  it("offers Face ID beside the password and says so while waiting", () => {
    render(<StepUpDialog open pending error={null} failures={0} withPassword passkey="Touch ID" onSubmit={() => undefined} onCancel={() => undefined} />);
    expect(screen.getByRole("button", { name: "Waiting for Touch ID" })).toBeDisabled();
    expect(screen.getByText("Use Touch ID, or enter your password to go on.")).toBeInTheDocument();
  });
});

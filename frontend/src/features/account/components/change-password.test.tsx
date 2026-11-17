import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

const mutate = vi.fn();

vi.mock("@/features/auth/api/hooks", () => ({
  useChangePassword: () => ({ mutate, reset: vi.fn(), isPending: false, isError: false, error: null }),
}));
vi.mock("@/features/auth/components/session-provider", () => ({
  useSession: () => ({ session: { user: { email: "harjeet@example.com" } } }),
}));

import { ChangePassword, signedOutNote } from "./change-password";

describe("ChangePassword", () => {
  it("holds back a new password that breaks the rules, then sends both passwords", async () => {
    const user = userEvent.setup();
    render(<ChangePassword />);
    await user.click(screen.getByRole("button", { name: "Change password" }));
    await user.type(screen.getByLabelText("Current password"), "Old-Saddle-Pass-11");
    await user.type(screen.getByLabelText("New password"), "short");
    await user.click(screen.getByRole("button", { name: "Change password" }));
    expect(screen.getByText("Choose a password that meets the rules below.")).toBeTruthy();
    expect(mutate).not.toHaveBeenCalled();

    await user.clear(screen.getByLabelText("New password"));
    await user.type(screen.getByLabelText("New password"), "Brass-Buckle-Canyon-58");
    await user.click(screen.getByRole("button", { name: "Change password" }));
    expect(mutate).toHaveBeenCalledWith({ current_password: "Old-Saddle-Pass-11", new_password: "Brass-Buckle-Canyon-58" }, expect.anything());
  });

  it("says in plain words how many other devices were signed out", () => {
    expect(signedOutNote(0)).toBe("Your password is changed.");
    expect(signedOutNote(1)).toBe("Your password is changed, and 1 other device was signed out.");
    expect(signedOutNote(3)).toBe("Your password is changed, and 3 other devices were signed out.");
  });
});

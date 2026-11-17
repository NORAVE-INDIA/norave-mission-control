import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

const mutate = vi.fn();
let success = false;

vi.mock("../api/hooks", () => ({
  useForgotPassword: () => ({ mutate, isPending: false, isSuccess: success }),
  useTurnstileSiteKey: () => ({ siteKey: "test", ready: true }),
}));
vi.mock("@/components/shared/turnstile", () => ({
  Turnstile: ({ onToken }: { onToken: (t: string | null) => void }) => (
    <button type="button" onClick={() => onToken("token-1")}>
      Pass check
    </button>
  ),
}));

import { ForgotForm } from "./forgot-form";

describe("ForgotForm", () => {
  it("asks for a real email and the security check before sending", async () => {
    success = false;
    const user = userEvent.setup();
    render(<ForgotForm />);
    await user.click(screen.getByRole("button", { name: "Send me a link" }));
    expect(screen.getByText("Enter the email you sign in with.")).toBeTruthy();
    await user.type(screen.getByLabelText("Email"), "harjeet@example.com");
    await user.click(screen.getByRole("button", { name: "Send me a link" }));
    expect(screen.getByText("Please complete the check and try again.")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Pass check" }));
    await user.click(screen.getByRole("button", { name: "Send me a link" }));
    expect(mutate).toHaveBeenCalledWith({ email: "harjeet@example.com", turnstile_token: "token-1" }, expect.anything());
  });

  it("says the same thing whether or not the email is on the team", () => {
    success = true;
    render(<ForgotForm />);
    expect(screen.getByRole("heading", { name: "Check your email" })).toBeTruthy();
    expect(screen.getByText(/If .* belongs to someone on the team/)).toBeTruthy();
  });
});

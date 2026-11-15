import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/lib/api/client";
import { stubApi } from "@/test/api-mock";

import { LoginCodeSwitch, switchMessage } from "./login-code-switch";

vi.mock("@/features/auth/components/session-provider", () => ({
  useSession: () => ({ session: { user: { id: "u1", full_name: "Test Person", email: "t@example.invalid", role: "owner", two_factor: true }, permissions: [] } }),
}));

afterEach(() => vi.unstubAllGlobals());

describe("switchMessage", () => {
  it("says to confirm first when the confirm dialog was closed", () => {
    const e = new ApiError(403, "STEP_UP_REQUIRED", "Please enter a fresh code from your authenticator app.");
    expect(switchMessage(e)).toBe("Confirm it is you first to change your login code.");
  });

  it("keeps the usual words for a wrong password", () => {
    const e = new ApiError(401, "INVALID_CODE", "That password is not right.");
    expect(switchMessage(e)).toBe("That password is not right.");
  });
});

describe("turning the login code off", () => {
  it("asks only to confirm: the fresh code is the check, no password is typed or sent", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/auth/login-code/off") && init.method === "POST" ? [204, null] : undefined)]);
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
        <LoginCodeSwitch />
      </QueryClientProvider>,
    );
    await user.click(screen.getByRole("switch", { name: "Ask for a login code" }));
    expect(await screen.findByText("Turn off your login code?")).toBeInTheDocument();
    expect(screen.queryByLabelText("Your password")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Turn off" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/auth/login-code/off"))).toBe(true));
    const sent = calls.find((c) => c.url.endsWith("/v1/auth/login-code/off"));
    expect(JSON.parse(String(sent?.init.body ?? "{}"))).toEqual({});
  });
});

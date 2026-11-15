import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { InviteScanStep } from "./invite-scan-step";

afterEach(() => vi.unstubAllGlobals());

describe("InviteScanStep", () => {
  it("clears the boxes and focuses the first one after a wrong code", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(() => Promise.resolve(new Response(JSON.stringify({ error: { code: "INVALID_CODE", message: "That code is not right." } }), { status: 401 }))),
    );
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
        <InviteScanStep token="t" enrol={{ otpauth_url: "otpauth://x", qr_png: "data:image/png;base64,AA==", secret: "ABCDEFGH" }} onBack={() => undefined} onDone={() => undefined} onSkipped={() => undefined} />
      </QueryClientProvider>,
    );
    const user = userEvent.setup();
    const first = () => screen.getByLabelText("Authentication code, digit 1 of 6") as HTMLInputElement;
    await user.click(first());
    await user.keyboard("123456");
    expect(await screen.findByText("That code is not right.")).toBeInTheDocument();
    await waitFor(() => expect(first()).toHaveFocus());
    for (let i = 1; i <= 6; i++) expect((screen.getByLabelText(`Authentication code, digit ${i} of 6`) as HTMLInputElement).value).toBe("");
  });

  it("asks before skipping the code, then joins with the password alone", async () => {
    const session = {
      csrf_token: "c",
      permissions: [],
      expires_at: "2026-11-16T12:00:00Z",
      idle_expires_at: "2026-11-15T12:30:00Z",
      step_up_until: null,
      user: { id: "u1", full_name: "Test Person", email: "t@example.com", role: "editor", avatar_url: null, two_factor: false },
    };
    const fetchMock = vi.fn((input: RequestInfo | URL) =>
      Promise.resolve(
        String(input).endsWith("/skip-code")
          ? new Response(JSON.stringify({ next: "done", session }), { status: 200 })
          : new Response(JSON.stringify({ error: { code: "NOT_EXPECTED", message: "unexpected call" } }), { status: 500 }),
      ),
    );
    vi.stubGlobal("fetch", fetchMock);
    const onSkipped = vi.fn();
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
        <InviteScanStep token="t" enrol={{ otpauth_url: "otpauth://x", qr_png: "data:image/png;base64,AA==", secret: "ABCDEFGH" }} onBack={() => undefined} onDone={() => undefined} onSkipped={onSkipped} />
      </QueryClientProvider>,
    );
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Skip for now" }));
    expect(await screen.findByText("Continue without a login code?")).toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Continue with my password" }));
    await waitFor(() => expect(onSkipped).toHaveBeenCalledTimes(1));
    expect(String(fetchMock.mock.calls[0]?.[0])).toContain("/v1/auth/invites/t/skip-code");
  });
});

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
        <InviteScanStep token="t" enrol={{ otpauth_url: "otpauth://x", qr_png: "data:image/png;base64,AA==", secret: "ABCDEFGH" }} onBack={() => undefined} onDone={() => undefined} />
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
});

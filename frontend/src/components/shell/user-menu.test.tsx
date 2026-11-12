import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const hardNavigate = vi.fn();
vi.mock("@/lib/api/client", async (orig) => ({ ...(await orig<typeof import("@/lib/api/client")>()), hardNavigate: (to: string) => hardNavigate(to) }));
vi.mock("@/features/auth/components/session-provider", () => ({
  useSession: () => ({ session: { user: { id: "1", full_name: "Asha Rao", email: "asha@norave.in", role: "owner" } }, can: () => true }),
}));

import { UserMenu } from "./user-menu";

function reply(status: number, body: unknown) {
  return Promise.resolve(new Response(body === null ? null : JSON.stringify(body), { status }));
}

function setup() {
  const qc = new QueryClient();
  qc.setQueryData(["x"], 1);
  render(
    <QueryClientProvider client={qc}>
      <UserMenu />
    </QueryClientProvider>,
  );
  return { qc, user: userEvent.setup() };
}

async function signOut(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: /Account menu/ }));
  await user.click(await screen.findByRole("menuitem", { name: /Sign out/ }));
}

beforeEach(() => hardNavigate.mockClear());
afterEach(() => vi.unstubAllGlobals());

describe("sign out", () => {
  it("clears caches and goes to sign in after the server says yes", async () => {
    vi.stubGlobal("fetch", vi.fn(() => reply(204, null)));
    const { qc, user } = setup();
    await signOut(user);
    await waitFor(() => expect(hardNavigate).toHaveBeenCalledWith("/login"));
    expect(qc.getQueryData(["x"])).toBeUndefined();
  });
  it("also leaves when the session was already gone", async () => {
    vi.stubGlobal("fetch", vi.fn(() => reply(401, { error: { code: "UNAUTHENTICATED", message: "Sign in." } })));
    const { user } = setup();
    await signOut(user);
    await waitFor(() => expect(hardNavigate).toHaveBeenCalledWith("/login"));
  });
  it("stays put, keeps caches and offers another try on any other failure", async () => {
    const fetchMock = vi.fn(() => reply(500, { error: { code: "INTERNAL", message: "Boom." } }));
    vi.stubGlobal("fetch", fetchMock);
    const { qc, user } = setup();
    await signOut(user);
    expect(await screen.findByText("We could not sign you out. Please try again.")).toBeInTheDocument();
    expect(hardNavigate).not.toHaveBeenCalled();
    expect(qc.getQueryData(["x"])).toBe(1);
    const again = screen.getByRole("menuitem", { name: /Sign out/ });
    expect(again).not.toHaveAttribute("aria-disabled", "true");
    fetchMock.mockImplementation(() => reply(204, null));
    await user.click(again);
    await waitFor(() => expect(hardNavigate).toHaveBeenCalledWith("/login"));
  });
  it("also stays put when the server cannot be reached", async () => {
    vi.stubGlobal("fetch", vi.fn(() => Promise.reject(new TypeError("offline"))));
    const { user } = setup();
    await signOut(user);
    expect(await screen.findByText("We could not sign you out. Please try again.")).toBeInTheDocument();
    expect(hardNavigate).not.toHaveBeenCalled();
  });
});

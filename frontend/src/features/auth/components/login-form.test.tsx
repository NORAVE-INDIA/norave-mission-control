import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

const navigate = vi.fn();
let session: () => Promise<unknown> = () => Promise.resolve({});

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }), useSearchParams: () => new URLSearchParams("next=/campaigns") }));
vi.mock("@/lib/api/client", async (real) => ({ ...(await real<typeof import("@/lib/api/client")>()), hardNavigate: (to: string) => navigate(to) }));
vi.mock("../api/hooks", () => ({
  sessionQueryFn: () => session(),
  useLogin: () => ({ mutate: vi.fn(), reset: vi.fn(), isPending: false, isSuccess: false }),
  usePasskeySignIn: () => ({ mutate: vi.fn(), reset: vi.fn(), isPending: false, isSuccess: false }),
  useTurnstileSiteKey: () => ({ siteKey: "test", ready: true }),
}));
vi.mock("../lib/passkey", () => ({ usePasskeyDevice: () => ({ supported: false }) }));
vi.mock("@/components/shared/turnstile", () => ({ Turnstile: () => null }));

import { ApiError } from "@/lib/api/client";

import { LoginForm } from "./login-form";

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <LoginForm />
    </QueryClientProvider>,
  );
}

afterEach(() => navigate.mockReset());

describe("LoginForm", () => {
  it("sends someone still signed in straight in, without asking them to sign in again", async () => {
    session = () => Promise.resolve({ user: { id: "u1" } });
    show();
    await waitFor(() => expect(navigate).toHaveBeenCalledWith("/campaigns"));
    expect(screen.queryByRole("heading", { name: "Sign in" })).not.toBeInTheDocument();
  });

  it("shows the form to someone signed out", async () => {
    session = () => Promise.reject(new ApiError(401, "UNAUTHENTICATED", "Sign in."));
    show();
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeInTheDocument();
    expect(navigate).not.toHaveBeenCalled();
  });
});

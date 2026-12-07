import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { usePasskeySignIn, useStepUp } from "./hooks";

const get = vi.fn();
Object.defineProperty(navigator, "credentials", { value: { get, create: vi.fn() }, configurable: true });

const buf = (...b: number[]) => new Uint8Array(b).buffer;
get.mockResolvedValue({
  id: "AQI",
  rawId: buf(1, 2),
  type: "public-key",
  response: { clientDataJSON: buf(123, 125), authenticatorData: buf(5), signature: buf(6), userHandle: buf(7) },
  getClientExtensionResults: () => ({}),
  authenticatorAttachment: "platform",
});

function wrapper({ children }: { children: ReactNode }) {
  return <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>{children}</QueryClientProvider>;
}

const question = { publicKey: { challenge: "AAE" } };
const session = {
  user: { id: "u1", email: "t@example.invalid", full_name: "T", role: "owner" },
  permissions: [],
  csrf_token: "c",
  expires_at: "2026-12-08T10:00:00Z",
  idle_expires_at: "2026-12-08T10:00:00Z",
  step_up_until: null,
};

afterEach(() => vi.unstubAllGlobals());

describe("passkey requests", () => {
  it("signs in: asks for a question, then sends the device's answer", async () => {
    const { calls } = stubApi([
      (url) => (url.endsWith("/v1/auth/passkey/sign-in/options") ? [200, question] : undefined),
      (url) => (url.endsWith("/v1/auth/passkey/sign-in") ? [200, { next: "done", session }] : undefined),
    ]);
    const { result } = renderHook(() => usePasskeySignIn(), { wrapper });
    await act(() => result.current.mutateAsync());
    expect(calls.map((c) => c.url.replace(/^.*\/v1/, "/v1"))).toEqual(["/v1/auth/passkey/sign-in/options", "/v1/auth/passkey/sign-in"]);
    expect(JSON.parse(String(calls[1].init.body)).credential).toMatchObject({ rawId: "AQI", response: { signature: "Bg", userHandle: "Bw" } });
  });

  it("confirms a step with a passkey on its own routes, never the code route", async () => {
    const { calls } = stubApi([
      (url) => (url.endsWith("/v1/auth/step-up/passkey/options") ? [200, question] : undefined),
      (url) => (url.endsWith("/v1/auth/step-up/passkey") ? [200, { step_up_until: "2026-12-08T10:05:00Z" }] : undefined),
    ]);
    const { result } = renderHook(() => useStepUp(), { wrapper });
    await act(() => result.current.mutateAsync({ passkey: true }));
    expect(calls.map((c) => c.url.replace(/^.*\/v1/, "/v1"))).toEqual(["/v1/auth/step-up/passkey/options", "/v1/auth/step-up/passkey"]);
  });
});

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Passkey } from "@/features/auth/api/schemas";
import { stubApi } from "@/test/api-mock";

import { Passkeys } from "./passkeys";

// A browser that can make passkeys: jsdom has none of its own.
const create = vi.fn();
Object.defineProperty(navigator, "credentials", { value: { create, get: vi.fn() }, configurable: true });
Object.defineProperty(window, "PublicKeyCredential", { value: function PublicKeyCredential() {}, configurable: true });

afterEach(() => {
  vi.unstubAllGlobals();
  create.mockReset();
});

const buf = (...b: number[]) => new Uint8Array(b).buffer;

function setup(start: Passkey[]) {
  let items = [...start];
  const api = stubApi([
    (url, init) => (url.endsWith("/v1/auth/passkeys") && (init.method ?? "GET") === "GET" ? [200, { items }] : undefined),
    (url, init) => (url.endsWith("/v1/auth/passkeys/options") && init.method === "POST" ? [200, { publicKey: { challenge: "AAE", rp: { name: "NORAVÉ Mission Control" }, user: { id: "Ag", name: "t" } } }] : undefined),
    (url, init) => {
      if (!url.endsWith("/v1/auth/passkeys") || init.method !== "POST") return undefined;
      const made = { id: "k2", name: JSON.parse(String(init.body)).name, created_at: "2026-12-08T05:00:00Z", last_used_at: null };
      items = [...items, made];
      return [201, made];
    },
    (url, init) => {
      if (!url.endsWith("/v1/auth/passkeys/k1") || init.method !== "DELETE") return undefined;
      items = items.filter((p) => p.id !== "k1");
      return [204, null];
    },
  ]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <Passkeys />
    </QueryClientProvider>,
  );
  return { ...api, user: userEvent.setup() };
}

describe("Face ID and passkeys", () => {
  it("lists your passkeys and removes one after you confirm", async () => {
    const { user, calls } = setup([{ id: "k1", name: "Safari on iPhone", created_at: "2026-12-07T23:40:00Z", last_used_at: null }]);
    expect(await screen.findByText("Safari on iPhone")).toBeInTheDocument();
    expect(screen.getByText(/Added 8 Dec 2026, not used yet/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Remove Safari on iPhone" }));
    expect(await screen.findByText("Remove this passkey?")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Remove" }));
    expect(await screen.findByText("No passkeys yet")).toBeInTheDocument();
    expect(calls.some((c) => c.init.method === "DELETE")).toBe(true);
  });

  it("adds a passkey from this device and shows it in the list", async () => {
    create.mockResolvedValue({
      id: "AQI",
      rawId: buf(1, 2),
      type: "public-key",
      response: { clientDataJSON: buf(123, 125), attestationObject: buf(9), getTransports: () => ["internal"] },
      getClientExtensionResults: () => ({}),
      authenticatorAttachment: "platform",
    });
    const { user, calls } = setup([]);
    expect(await screen.findByText("No passkeys yet")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Add a passkey" }));
    await waitFor(() => expect(screen.queryByText("No passkeys yet")).not.toBeInTheDocument());
    const saved = calls.find((c) => c.url.endsWith("/v1/auth/passkeys") && c.init.method === "POST");
    const body = JSON.parse(String(saved?.init.body));
    expect(body.credential).toMatchObject({ rawId: "AQI", response: { attestationObject: "CQ", transports: ["internal"] } });
    expect(typeof body.name).toBe("string");
    expect(screen.getByText(body.name)).toBeInTheDocument();
  });

  it("says so plainly when the device check is cancelled", async () => {
    create.mockRejectedValue(new DOMException("x", "NotAllowedError"));
    const { user } = setup([]);
    await user.click(await screen.findByRole("button", { name: "Add a passkey" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("That was cancelled or took too long. Please try again.");
  });
});

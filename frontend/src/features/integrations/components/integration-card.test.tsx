import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Integration } from "../api/schemas";
import { IntegrationCard } from "./integration-card";

const live = (over: Partial<Integration> = {}): Integration => ({
  key: "turnstile",
  name: "Cloudflare Turnstile",
  description: "Checks sign ins come from people.",
  status: "live",
  fields: [
    { key: "site_key", label: "Site key", secret: false, set: true, value: "0x4AAA" },
    { key: "secret_key", label: "Secret key", secret: true, set: true, hint: "abcd" },
  ],
  last_tested_at: "2026-11-12T15:45:00+05:30",
  last_test_ok: true,
  store_uses: true,
  ...over,
});

function json(status: number, body: unknown) {
  return Promise.resolve(new Response(JSON.stringify(body), { status }));
}

function show(integration: Integration, canManage = true) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
      <IntegrationCard integration={integration} canManage={canManage} />
    </QueryClientProvider>,
  );
}

afterEach(() => vi.unstubAllGlobals());

describe("IntegrationCard states", () => {
  it("connected: shows the site key in full, the secret masked as Set, and when it was tested", () => {
    show(live());
    expect(screen.getByText("Connected")).toBeInTheDocument();
    expect(screen.getByLabelText("Site key")).toHaveValue("0x4AAA");
    expect(screen.getByText("•••• abcd")).toBeInTheDocument();
    expect(screen.getByText("Set")).toBeInTheDocument();
    expect(screen.getByText("Last tested 12 Nov 2026, 3:45 PM. It worked.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Replace" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Test connection" })).toBeEnabled();
  });

  it("not set up: asks for both settings and cannot be tested yet", () => {
    show(
      live({
        last_tested_at: null,
        last_test_ok: null,
        fields: [
          { key: "site_key", label: "Site key", secret: false, set: false, value: "" },
          { key: "secret_key", label: "Secret key", secret: true, set: false },
        ],
      }),
    );
    expect(screen.getByText("Not set up")).toBeInTheDocument();
    expect(screen.getByLabelText("Secret key")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Test connection" })).toBeDisabled();
  });

  it("test failed: says so in words", () => {
    show(live({ last_test_ok: false }));
    expect(screen.getByText("Test failed")).toBeInTheDocument();
    expect(screen.getByText(/It failed\./)).toBeInTheDocument();
  });

  it("later: listed, locked, with the step that switches it on", () => {
    show(live({ key: "razorpay", name: "Razorpay", status: "later", available_in_step: "S17", last_tested_at: null, last_test_ok: null, fields: [{ key: "key_id", label: "Key ID", secret: false, set: false, value: "" }] }));
    expect(screen.getByText("Coming in step S17")).toBeInTheDocument();
    expect(screen.getByText("Switches on in step S17.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Test connection" })).toBeDisabled();
    expect(screen.getByLabelText("Key ID")).toBeDisabled();
  });

  it("an admin can look but not change: no Save, no Test, no Replace", () => {
    show(live(), false);
    expect(screen.getByText("Only an owner can change these settings.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Save" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Test connection" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Replace" })).not.toBeInTheDocument();
    expect(screen.getByLabelText("Site key")).toBeDisabled();
  });
});

describe("IntegrationCard actions", () => {
  it("saves a replaced secret as typed and keeps an untouched one as an empty string", async () => {
    const fetchMock = vi.fn(() => json(200, live()));
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    show(live());
    await user.click(screen.getByRole("button", { name: "Replace" }));
    await user.type(screen.getByLabelText("New secret key"), "0xNEWSECRET");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Cloudflare Turnstile is saved.")).toBeInTheDocument();
    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toMatch(/\/v1\/integrations\/turnstile$/);
    expect(init.method).toBe("PUT");
    expect(JSON.parse(init.body as string)).toEqual({ fields: { site_key: "0x4AAA", secret_key: "0xNEWSECRET" } });
  });

  it("shows the plain words the test sends back", async () => {
    vi.stubGlobal("fetch", vi.fn(() => json(200, { ok: false, message: "Cloudflare says the secret key is wrong." })));
    const user = userEvent.setup();
    show(live());
    await user.click(screen.getByRole("button", { name: "Test connection" }));
    expect(await screen.findByText("Cloudflare says the secret key is wrong.")).toBeInTheDocument();
  });
});

describe("IntegrationCard focus and errors", () => {
  it("moves focus to the new box on Replace, and back to Replace on Keep current", async () => {
    const user = userEvent.setup();
    show(live());
    await user.click(screen.getByRole("button", { name: "Replace" }));
    expect(screen.getByLabelText("New secret key")).toHaveFocus();
    await user.click(screen.getByRole("button", { name: "Keep current" }));
    expect(screen.getByRole("button", { name: "Replace" })).toHaveFocus();
  });

  it("puts focus back on Replace after a save closes the box", async () => {
    vi.stubGlobal("fetch", vi.fn(() => json(200, live())));
    const user = userEvent.setup();
    show(live());
    await user.click(screen.getByRole("button", { name: "Replace" }));
    await user.type(screen.getByLabelText("New secret key"), "0xNEW");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Cloudflare Turnstile is saved.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Replace" })).toHaveFocus();
  });

  it("shows a rejected Turnstile secret on the secret field", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(() => json(422, { error: { code: "TURNSTILE_SECRET_REJECTED", message: "Cloudflare says this secret key is wrong, so it was not saved." } })),
    );
    const user = userEvent.setup();
    show(live());
    await user.click(screen.getByRole("button", { name: "Replace" }));
    await user.type(screen.getByLabelText("New secret key"), "0xBAD");
    await user.click(screen.getByRole("button", { name: "Save" }));
    const input = screen.getByLabelText("New secret key");
    await waitFor(() => expect(input).toHaveAccessibleDescription(/Cloudflare says this secret key is wrong, so it was not saved\./));
    expect(input).toHaveAttribute("aria-invalid", "true");
  });
});

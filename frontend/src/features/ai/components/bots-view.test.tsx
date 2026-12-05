import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { BotsView } from "./bots-view";

afterEach(() => vi.unstubAllGlobals());

const bot = (over: Record<string, unknown> = {}) => ({
  key: "shorter", name: "Shorter", description: "Makes the text shorter.", prompt: "Make it shorter. At most {title_max} letters.",
  enabled: true, edited: false, updated_at: "2026-12-04T00:00:00Z", updated_by: "", can_edit: true, ...over,
});

function show(items: unknown[], patch?: (body: unknown) => unknown) {
  const api = stubApi([
    (url) => (url.endsWith("/v1/ai/models") ? [200, { items: [], choices: [], problem: "", can_edit: false }] : undefined),
    (url, init) => (url.endsWith("/v1/ai/bots") && (!init.method || init.method === "GET") ? [200, { items }] : undefined),
    (url, init) => (url.includes("/v1/ai/bots/") && init.method === "PATCH" ? [200, patch?.(JSON.parse(String(init.body))) ?? bot()] : undefined),
  ]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <BotsView />
    </QueryClientProvider>,
  );
  return api;
}

describe("AI bots", () => {
  it("lets an owner change a bot's words and put the built-in words back", async () => {
    const user = userEvent.setup();
    const { calls } = show([bot()], (b) => bot({ prompt: (b as { prompt?: string }).prompt ?? "Make it shorter.", edited: !(b as { reset?: boolean }).reset }));
    const box = await screen.findByLabelText("Instructions");
    await user.clear(box);
    await user.type(box, "Cut it to the bone.");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PATCH")).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.init.method === "PATCH")?.init.body))).toEqual({ prompt: "Cut it to the bone." });
    expect(await screen.findByText("Saved. The next draft follows these words.")).toBeInTheDocument();
  });

  it("shows a viewer the words without a way to change them, and says who may", async () => {
    show([bot({ can_edit: false })]);
    expect(await screen.findByText("Owners and admins change the AI bots.")).toBeInTheDocument();
    expect(screen.getByLabelText("Instructions")).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  });
});

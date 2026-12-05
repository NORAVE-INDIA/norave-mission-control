import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { ModelsCard, readsAbout } from "./models-card";

afterEach(() => vi.unstubAllGlobals());

const item = (over: Record<string, unknown> = {}) => ({
  purpose: "bill_reading", label: "Reading bills", what: "Scan a bill in Expenses.", model: "qwen/qwen3.8-27b", default: "qwen/qwen3.8-27b",
  offered: true, default_offered: true, updated_by: "", updated_at: "0001-01-01T00:00:00Z", ...over,
});
const choices = [
  { id: "meta/vision-x", maker: "Meta", context: 131072, added: "2026-12-05T00:00:00Z" },
  { id: "qwen/qwen3.8-27b", maker: "Alibaba Cloud", context: 131072, added: "2026-12-05T00:00:00Z" },
  { id: "text/only", maker: "Meta", context: 8192, added: "2026-12-05T00:00:00Z" },
];
const view = (over: Record<string, unknown> = {}) => ({ items: [item()], choices, problem: "", can_edit: true, ...over });

function show(get: unknown, put?: (body: Record<string, unknown>) => [number, unknown]) {
  const api = stubApi([
    (url, init) => (url.endsWith("/v1/ai/models") && (!init.method || init.method === "GET") ? [200, get] : undefined),
    (url, init) => (url.includes("/v1/ai/models/") && init.method === "PUT" ? put?.(JSON.parse(String(init.body))) : undefined),
  ]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <ModelsCard />
    </QueryClientProvider>,
  );
  return api;
}

describe("AI models", () => {
  it("says how much a model reads in plain words", () => {
    expect(readsAbout(131072)).toBe("reads about 98,000 words at once");
    expect(readsAbout(0)).toBe("");
  });

  it("lists Groq's models with their details and saves the one chosen", async () => {
    const user = userEvent.setup();
    const { calls } = show(view(), (b) => [200, view({ items: [item({ model: String(b.model), updated_by: "Simran Dhindsa", updated_at: "2026-12-05T10:00:00Z" })] })]);
    await user.click(await screen.findByRole("combobox", { name: "Reading bills" }));
    expect(await screen.findByRole("option", { name: /qwen\/qwen3\.8-27b \(default\)/ })).toBeInTheDocument();
    expect(screen.getAllByText("Meta · reads about 98,000 words at once · added 5 Dec 2026")).toHaveLength(1);
    expect(screen.getByText("Meta · reads about 6,000 words at once · added 5 Dec 2026")).toBeInTheDocument();
    await user.click(screen.getByRole("option", { name: /meta\/vision-x/ }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PUT")).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.init.method === "PUT")?.init.body))).toEqual({ model: "meta/vision-x" });
    expect(await screen.findByText("Saved. Reading bills now uses meta/vision-x.")).toBeInTheDocument();
    expect(screen.getByText(/Chosen by Simran Dhindsa/)).toBeInTheDocument();
  });

  it("shows Groq's reason when a model cannot do the job", async () => {
    const user = userEvent.setup();
    const why = "This model could not read a picture. Choose another. Groq said: This model does not support image input.";
    show(view(), () => error(400, "VALIDATION", why, { model: why }));
    await user.click(await screen.findByRole("combobox", { name: "Reading bills" }));
    await user.click(await screen.findByRole("option", { name: /text\/only/ }));
    expect(await screen.findByText(/does not support image input/)).toHaveClass("text-danger");
    // The menu goes back to the saved model.
    expect(screen.getByRole("combobox", { name: "Reading bills" })).toHaveTextContent("qwen/qwen3.8-27b");
  });

  it("asks before putting the default model back", async () => {
    const user = userEvent.setup();
    const { calls } = show(view({ items: [item({ model: "meta/vision-x" })] }), () => [200, view()]);
    await user.click(await screen.findByRole("button", { name: "Use the default" }));
    expect(calls.some((c) => c.init.method === "PUT")).toBe(false);
    expect(await screen.findByText("Put the default model back?")).toBeInTheDocument();
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Use the default" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PUT")).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.init.method === "PUT")?.init.body))).toEqual({ reset: true });
  });

  it("says when Groq withdrew the chosen model", async () => {
    show(view({ items: [item({ model: "old/gone", offered: false })] }));
    expect(await screen.findByText(/Groq no longer offers old\/gone, so the default is used/)).toBeInTheDocument();
  });

  it("shows a viewer the models without a menu, and says who chooses", async () => {
    show(view({ can_edit: false, choices: [], items: [item({ offered: null, default_offered: null })] }));
    expect(await screen.findByText("Owners and admins choose the models.")).toBeInTheDocument();
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.queryByRole("button", { name: "Use the default" })).toBeNull();
    expect(screen.getByText("qwen/qwen3.8-27b")).toBeInTheDocument();
  });

  it("still puts the default back while Groq's list cannot load", async () => {
    const user = userEvent.setup();
    const { calls } = show(view({ choices: [], problem: "Groq's list could not load. Try again in a moment.", problem_code: "unreachable", items: [item({ model: "meta/vision-x", offered: null })] }), () => [200, view()]);
    expect(await screen.findByRole("button", { name: "Try again" })).toBeInTheDocument();
    expect(screen.queryByRole("combobox")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Use the default" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Use the default" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PUT")).toBe(true));
  });

  it("offers Try again when the card cannot load", async () => {
    const user = userEvent.setup();
    let fail = true;
    stubApi([(url) => (url.endsWith("/v1/ai/models") ? (fail ? error(500, "INTERNAL", "Something went wrong.") : [200, view()]) : undefined)]);
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <ModelsCard />
      </QueryClientProvider>,
    );
    expect(await screen.findByText("The models could not load.")).toBeInTheDocument();
    fail = false;
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByRole("combobox", { name: "Reading bills" })).toBeInTheDocument();
  });

  it("points to Integrations when no key is saved", async () => {
    show(view({ choices: [], problem: "Save the Groq key in Integrations first.", problem_code: "no_key", items: [item({ offered: null, default_offered: null })] }));
    expect(await screen.findByRole("link", { name: "Open Integrations" })).toHaveAttribute("href", "/integrations");
    expect(screen.queryByRole("combobox")).toBeNull();
  });
});

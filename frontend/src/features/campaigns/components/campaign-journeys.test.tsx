import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi, type Route } from "@/test/api-mock";

import { type Journey, type Journeys, waitChoices, waitText } from "../api/journeys";
import { checkDraft } from "./campaign-email-editor";
import { CampaignJourneys, journeyResults } from "./campaign-journeys";

afterEach(() => vi.unstubAllGlobals());

const words = { subject: "Your cart is still here", body: "{first_name}, it waits.", button_label: "Finish your order", button_path: "/cart" };
const checkout: Journey = {
  kind: "checkout_left", title: "Checkout left behind", when: "An order is left unpaid", who: "That person, if they said yes to offers", on: false, on_since: null,
  wait_hours: 3, min_wait: 1, max_wait: 72, wait_days: false, batch: false, words, defaults: words, sent: 4, waiting: 1, unsubscribed: 0, updated_by: "", updated_at: "2026-12-09T09:00:00Z",
};
const batch: Journey = {
  ...checkout, kind: "batch_opening", title: "Batch opening", when: "A product's batch opens", who: "The Every new batch list", on: true, on_since: "2026-12-09T09:00:00Z",
  wait_hours: 0, min_wait: 0, max_wait: 0, batch: true, sent: 0, waiting: 0,
  words: { subject: "{product}: {batch} is open", body: "{first_name}, {batch} of {product} is open.", button_label: "Reserve yours", button_path: "" },
};
const data: Journeys = { items: [batch, checkout], daily_share: 60, team_only: true, can_edit: true, can_switch: true };

function show(routes: Route[]) {
  const api = stubApi(routes);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <CampaignJourneys />
    </QueryClientProvider>,
  );
  return api;
}

const list = (d: Journeys): Route => (url, init) => (url.endsWith("/v1/campaigns/journeys") && (init.method ?? "GET") === "GET" ? [200, d] : undefined);
const news: Route = (url) => (url.includes("/v1/news") ? [200, { items: [] }] : undefined);

describe("journeys", () => {
  it("shows a viewer each flow and why there are no buttons", async () => {
    show([list({ ...data, can_edit: false, can_switch: false }), news]);
    expect(await screen.findByText("Checkout left behind")).toBeInTheDocument();
    expect(screen.getByText("3 hours after")).toBeInTheDocument();
    expect(screen.getByText("At once")).toBeInTheDocument();
    expect(screen.getByText("Last 30 days: sent to 4. 1 waiting.")).toBeInTheDocument();
    expect(screen.getByText("Comes with reviews")).toBeInTheDocument();
    // The subject names the details the store fills in, never the raw {product}.
    expect(screen.getByRole("list", { name: "How Batch opening works" })).toHaveTextContent("Product: Batch is open");
    expect(screen.queryByText(/\{(product|batch)\}/)).not.toBeInTheDocument();
    expect(screen.getByText("Only owners, admins and editors change journeys. Only owners and admins switch journeys on or off.")).toBeInTheDocument();
    for (const name of ["Turn on", "Turn off", "Change the email"]) expect(screen.queryByRole("button", { name })).not.toBeInTheDocument();
  });

  it("lets an editor change the email but not switch", async () => {
    show([list({ ...data, can_switch: false }), news]);
    expect((await screen.findAllByRole("button", { name: "Change the email" })).length).toBe(2);
    expect(screen.queryByRole("button", { name: "Turn on" })).not.toBeInTheDocument();
    expect(screen.getByText("Only owners and admins switch journeys on or off.")).toBeInTheDocument();
  });

  it("switches a journey on only after asking", async () => {
    const user = userEvent.setup();
    const { calls } = show([list(data), news, (url) => (url.endsWith("/checkout_left/switch") ? [200, { ...data, items: [batch, { ...checkout, on: true }] }] : undefined)]);
    await user.click(await screen.findByRole("button", { name: "Turn on" }));
    expect(screen.getByText("From now on its email goes on its own. Nothing goes for what happened before it was switched on.")).toBeInTheDocument();
    await user.click(screen.getAllByRole("button", { name: "Turn on" }).at(-1)!);
    await waitFor(() => expect(screen.queryByRole("button", { name: "Turn on" })).not.toBeInTheDocument());
    const sent = calls.find((c) => c.url.endsWith("/checkout_left/switch"));
    expect(JSON.parse(String(sent?.init.body))).toEqual({ on: true });
  });

  it("saves a batch email with its wait and offers the product and batch", async () => {
    const user = userEvent.setup();
    const { calls } = show([
      list(data),
      news,
      (url) => (url.endsWith("/preview") ? [200, { subject: "The Ranger: Batch 02 is open", html: "<p>Hi</p>", text: "Hi" }] : undefined),
      (url, init) => (url.endsWith("/v1/campaigns/journeys/batch_opening") && init.method === "PUT" ? [200, data] : undefined),
    ]);
    await user.click((await screen.findAllByRole("button", { name: "Change the email" }))[0]!);
    for (const name of ["First name", "Product", "Batch"]) expect(screen.getByRole("button", { name })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save email" }));
    await waitFor(() => expect(screen.queryByRole("button", { name: "Save email" })).not.toBeInTheDocument());
    const sent = calls.find((c) => c.init.method === "PUT");
    expect(JSON.parse(String(sent?.init.body))).toEqual({ ...batch.words, wait_hours: 0, updated_at: batch.updated_at });
  });

  it("shows a new wait at once while it saves", async () => {
    const user = userEvent.setup();
    let answer: (r: [number, unknown]) => void = () => {};
    const saved = new Promise<[number, unknown]>((r) => (answer = r));
    show([list(data), news, (url, init) => (url.endsWith("/v1/campaigns/journeys/checkout_left") && init.method === "PUT" ? saved : undefined)]);
    const select = await screen.findByRole("combobox", { name: "Wait before the Checkout left behind email" });
    await user.click(select);
    await user.click(await screen.findByRole("option", { name: "1 hour after" }));
    await waitFor(() => expect(select).toHaveTextContent("1 hour after"));
    expect(select).toBeDisabled();
    answer([200, { ...data, items: [batch, { ...checkout, wait_hours: 1 }] }]);
    await waitFor(() => expect(select).toBeEnabled());
    expect(select).toHaveTextContent("1 hour after");
  });
});

describe("journey words", () => {
  it("writes the wait in words", () => {
    expect(waitText(checkout)).toBe("3 hours after");
    expect(waitText({ ...checkout, wait_hours: 1 })).toBe("1 hour after");
    expect(waitText({ wait_hours: 2160, wait_days: true, max_wait: 8760 })).toBe("90 days after");
    expect(waitText(batch)).toBe("At once");
  });

  it("offers the waits in range, always with the one set now", () => {
    expect(waitChoices(checkout)).toEqual([1, 2, 3, 6, 12, 24, 48, 72]);
    expect(waitChoices({ ...checkout, wait_hours: 5 })).toEqual([1, 2, 3, 5, 6, 12, 24, 48, 72]);
  });

  it("says when nothing went", () => expect(journeyResults({ sent: 0, waiting: 0, unsubscribed: 0 })).toBe("Nothing sent in the last 30 days."));

  it("needs only the button's words when it opens the product's page", () => {
    expect(checkDraft({ subject: "a", body: "b", button_label: "", button_path: "" }, true)).toHaveProperty("button_label");
    expect(checkDraft({ subject: "a", body: "b", button_label: "Reserve", button_path: "" }, true)).toEqual({});
  });
});

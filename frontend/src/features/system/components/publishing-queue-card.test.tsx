import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi } from "@/test/api-mock";

import { PublishingQueueCard } from "./publishing-queue-card";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
afterEach(() => vi.unstubAllGlobals());
beforeEach(() => {
  granted = ["content.view", "outbox.manage"];
});

const DEAD = { items: [{ id: "o1", event: "product.published", about: "Classic felt hat", attempts: 10, last_status: 503, last_error: "store said 503", created_at: "2026-11-12T10:15:00Z", next_attempt_at: null }], total: 1 };
const summary = (pending: number, dead: number) => (url: string) => (url.endsWith("/v1/outbox/summary") ? ([200, { pending, dead, oldest_pending_at: pending ? "2026-11-12T09:05:00Z" : null }] as [number, unknown]) : undefined);
const deadList = (url: string) => (url.includes("/v1/outbox?") ? ([200, DEAD] as [number, unknown]) : undefined);

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <PublishingQueueCard />
    </QueryClientProvider>,
  );
}

describe("PublishingQueueCard", () => {
  it("shows a skeleton first, then the empty message", async () => {
    stubApi([summary(0, 0)]);
    show();
    expect(screen.getByLabelText("Loading the publishing queue")).toBeInTheDocument();
    expect(await screen.findByText("Nothing waiting. All changes have reached the store.")).toBeInTheDocument();
  });

  it("counts what is waiting, with the oldest time in 12 hour form", async () => {
    stubApi([summary(2, 0)]);
    show();
    expect(await screen.findByText("2 changes are waiting. The store is tried again every 30 minutes.")).toBeInTheDocument();
    expect(screen.getByText("12 Nov 2026, 2:35 PM")).toBeInTheDocument();
  });

  it("lists what gave up by name, with the reason, and Retry sends it again", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([summary(0, 1), deadList, (url, init) => (url.endsWith("/v1/outbox/o1/retry") && init.method === "POST" ? ([200, {}] as [number, unknown]) : undefined)]);
    show();
    expect(await screen.findByText("1 change needs attention")).toBeInTheDocument();
    expect(await screen.findByText(/Product published/)).toBeInTheDocument();
    expect(screen.getByText(/Classic felt hat/)).toBeInTheDocument();
    expect(screen.getAllByText(/store said 503/)[0]).toBeVisible();
    await user.click(screen.getByRole("button", { name: /^Retry Product published/ }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/outbox/o1/retry"))).toBe(true));
  });

  it("names an order email plainly and opens its details", async () => {
    const user = userEvent.setup();
    const order = { items: [{ ...DEAD.items[0], event: "order.shipped", entity: "order", about: "NRV-1232", gave_up_at: "2026-11-12T11:15:00Z" }], total: 1 };
    stubApi([summary(0, 1), (url) => (url.includes("/v1/outbox?") ? ([200, order] as [number, unknown]) : undefined)]);
    show();
    expect(await screen.findByText(/On its way email/)).toBeInTheDocument();
    expect(screen.getByText(/NRV-1232/)).toBeInTheDocument();
    const toggle = screen.getByRole("button", { name: "Show details" });
    expect(screen.getByText("Asks the store to send the shopper the email for this order.")).not.toBeVisible();
    await user.click(toggle);
    expect(toggle).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByText("Asks the store to send the shopper the email for this order.")).toBeVisible();
    expect(screen.getByText("10 tries")).toBeVisible();
  });

  it("Dismiss sets one aside, and Dismiss all asks first", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([summary(0, 1), deadList, (url, init) => (/\/dismiss(-all)?$/.test(url) && init.method === "POST" ? ([200, {}] as [number, unknown]) : undefined)]);
    show();
    await user.click(await screen.findByRole("button", { name: /^Dismiss Product published/ }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/outbox/o1/dismiss"))).toBe(true));
    await user.click(await screen.findByRole("button", { name: "Dismiss all" }));
    expect(calls.some((c) => c.url.endsWith("/dismiss-all"))).toBe(false);
    await user.click(screen.getAllByRole("button", { name: "Dismiss all" }).at(-1)!);
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/outbox/dismiss-all"))).toBe(true));
  });

  it("Retry all asks first", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([summary(0, 1), deadList, (url) => (url.endsWith("/retry-all") ? ([200, {}] as [number, unknown]) : undefined)]);
    show();
    await user.click(await screen.findByRole("button", { name: "Retry all" }));
    expect(calls.some((c) => c.url.endsWith("/retry-all"))).toBe(false);
    await user.click(await screen.findByRole("button", { name: "Retry all", hidden: false }).then(() => screen.getAllByRole("button", { name: "Retry all" }).at(-1)!));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/retry-all"))).toBe(true));
  });

  it("shows counts but no Retry to a role without outbox.manage", async () => {
    granted = ["content.view"];
    const { calls } = stubApi([summary(0, 1)]);
    show();
    expect(await screen.findByText("1 change needs attention")).toBeInTheDocument();
    expect(screen.getByText("Only owners and admins can retry or dismiss them.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Retry / })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Retry all" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Dismiss all" })).not.toBeInTheDocument();
    expect(calls.some((c) => c.url.includes("/v1/outbox?"))).toBe(false);
  });

  it("says when the queue could not be checked", async () => {
    stubApi([]);
    show();
    expect(await screen.findByText("Could not check the queue.")).toBeInTheDocument();
  });
});

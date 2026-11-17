import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { product } from "@/features/catalog/test/fixtures";
import type { ReadinessItem } from "@/features/publish/api/schemas";
import { error, headerOf, stubApi } from "@/test/api-mock";

import { PublishDialog } from "./publish-dialog";

afterEach(() => vi.unstubAllGlobals());

const BLOCKER: ReadinessItem = { code: "NO_HSN", message: "Add the HSN code.", section: "legal", level: "required" };
const NOTE: ReadinessItem = { code: "NO_SEO_DESCRIPTION", message: "Add a search description.", section: "seo", level: "warning" };
const DIFF = { from_label: "Live", to_label: "Draft", changes: [{ field: "description", label: "Description", kind: "text", before: "Old", after: "New" }], unchanged_count: 4 };

function show(readiness: ReadinessItem[], publishedVersion = 1) {
  const onJump = vi.fn();
  const onPublished = vi.fn();
  const onOpenChange = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false }, queries: { retry: false } } })}>
      <PublishDialog open onOpenChange={onOpenChange} target={{ kind: "product", id: "p1" }} readiness={readiness} lock={{ version: 3 }} publishedVersion={publishedVersion} onJump={onJump} onPublished={onPublished} />
    </QueryClientProvider>,
  );
  return { onJump, onPublished, onOpenChange };
}

const publishRoute = (reply: [number, unknown]) => (url: string) => (url.endsWith("/publish") ? reply : undefined);
const diffRoute = (url: string) => (url.includes("/diff") ? ([200, DIFF] as [number, unknown]) : undefined);

describe("PublishDialog", () => {
  it("lists blockers as links, turns Publish off and says why", async () => {
    stubApi([diffRoute]);
    const { onJump, onOpenChange } = show([BLOCKER, NOTE]);
    expect(screen.getByRole("button", { name: "Publish" })).toBeDisabled();
    expect(screen.getByText("Publish is off until the items above are done.")).toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole("link", { name: "Add the HSN code." }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
    await waitFor(() => expect(onJump).toHaveBeenCalledWith(BLOCKER));
    // A warning is shown but never blocks.
    expect(screen.getByRole("link", { name: "Add a search description." })).toBeInTheDocument();
  });

  it("shows what changes from the diff when nothing blocks", async () => {
    stubApi([diffRoute]);
    show([NOTE]);
    expect(screen.getByRole("button", { name: "Publish" })).toBeEnabled();
    expect(await screen.findByText("Description")).toBeInTheDocument();
    expect(screen.getByText("4 fields unchanged")).toBeInTheDocument();
  });

  it("says it is the first time when nothing was published before", () => {
    const { calls } = stubApi([diffRoute]);
    show([], 0);
    expect(screen.getByText("This is the first time it goes on the store.")).toBeInTheDocument();
    expect(calls).toHaveLength(0);
  });

  it("counts the note and stops at 200", async () => {
    const user = userEvent.setup();
    stubApi([diffRoute]);
    show([]);
    expect(screen.getByText("0 of 200")).toBeInTheDocument();
    await user.click(screen.getByLabelText("Note (optional)"));
    await user.paste("x".repeat(201));
    expect(screen.getByText("201 of 200")).toBeInTheDocument();
    expect(screen.getByText("Keep the note to 200 characters or fewer.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Publish" })).toBeDisabled();
  });

  it("sends the version, the note and one Idempotency-Key, even on a double click", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([diffRoute, async (url) => (url.endsWith("/publish") ? (await new Promise((r) => setTimeout(r, 40)), [200, product({ status: "active" })] as [number, unknown]) : undefined)]);
    const { onPublished } = show([]);
    await user.type(screen.getByLabelText("Note (optional)"), "First release");
    await user.dblClick(screen.getByRole("button", { name: "Publish" }));
    await waitFor(() => expect(onPublished).toHaveBeenCalled());
    const posts = calls.filter((c) => c.url.endsWith("/publish"));
    expect(posts).toHaveLength(1);
    expect(JSON.parse(String(posts[0].init.body))).toEqual({ version: 3, note: "First release" });
    expect(headerOf(posts[0].init, "Idempotency-Key")).toMatch(/^[0-9a-f-]{36}$/);
  });

  it("a retry after a lost answer sends the same key", async () => {
    const user = userEvent.setup();
    let n = 0;
    const { calls } = stubApi([diffRoute, (url) => (url.endsWith("/publish") ? (++n === 1 ? error(503, "UNAVAILABLE", "Try again.") : [200, product()]) : undefined)]);
    const { onPublished } = show([]);
    await user.click(screen.getByRole("button", { name: "Publish" }));
    expect(await screen.findByText("Try again.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Publish" }));
    await waitFor(() => expect(onPublished).toHaveBeenCalled());
    const keys = calls.filter((c) => c.url.endsWith("/publish")).map((c) => headerOf(c.init, "Idempotency-Key"));
    expect(keys).toHaveLength(2);
    expect(keys[0]).toBe(keys[1]);
  });

  it("fills the list from a NOT_READY answer and turns Publish off", async () => {
    const user = userEvent.setup();
    stubApi([diffRoute, publishRoute(error(422, "NOT_READY", "Not ready.", { items: [BLOCKER] }))]);
    show([]);
    await user.click(screen.getByRole("button", { name: "Publish" }));
    expect(await screen.findByRole("link", { name: "Add the HSN code." })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Publish" })).toBeDisabled();
  });
});

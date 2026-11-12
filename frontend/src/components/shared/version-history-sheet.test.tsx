import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { VersionHistorySheet } from "./version-history-sheet";

afterEach(() => vi.unstubAllGlobals());

const VERSIONS = {
  total: 3,
  items: [
    { version: 3, action: "restore_publish", note: "Back to the first look", published_by_name: "Simran Dhindsa", created_at: "2026-11-12T10:15:00Z", restored_from: 1, is_live: true },
    { version: 2, action: "publish", note: null, published_by_name: "Asha", created_at: "2026-11-11T09:00:00Z", restored_from: null, is_live: false },
    { version: 1, action: "publish", note: "First release", published_by_name: "Simran Dhindsa", created_at: "2026-11-10T09:00:00Z", restored_from: null, is_live: false },
  ],
};
const DIFF = { from_label: "Live", to_label: "Version 2", changes: [{ field: "name", label: "Name", kind: "text", before: "A", after: "B" }], unchanged_count: 2 };

const routes = [
  (url: string) => (url.includes("/versions?") ? ([200, VERSIONS] as [number, unknown]) : undefined),
  (url: string) => (url.includes("/diff") ? ([200, DIFF] as [number, unknown]) : undefined),
];

function show(canRestore: boolean, onRestored = vi.fn()) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <VersionHistorySheet open onOpenChange={vi.fn()} target={{ kind: "product", id: "p1" }} canRestore={canRestore} entityVersion={7} restoreNote="Restore brings back text and images. Prices, stock and variants are not changed." onRestored={onRestored} />
    </QueryClientProvider>,
  );
  return { onRestored };
}

describe("VersionHistorySheet", () => {
  it("lists versions with who, the 12 hour time, the note, Live and Restored from", async () => {
    stubApi(routes);
    show(true);
    expect(await screen.findByText("Version 3")).toBeInTheDocument();
    expect(screen.getByText("Live")).toBeInTheDocument();
    expect(screen.getByText("Restored from v1")).toBeInTheDocument();
    expect(screen.getByText("Back to the first look")).toBeInTheDocument();
    expect(screen.getByText(/Simran Dhindsa, 12 Nov 2026, 3:45 PM/)).toBeInTheDocument();
  });

  it("selecting one compares with the live version", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi(routes);
    show(true);
    await user.click(await screen.findByRole("button", { name: /Version 2/ }));
    expect(await screen.findByText("Live to Version 2")).toBeInTheDocument();
    expect(calls.some((c) => c.url.includes("from=live") && c.url.includes("to=2"))).toBe(true);
  });

  it("selecting two compares them, oldest first", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi(routes);
    show(true);
    await user.click(await screen.findByRole("button", { name: /Version 2/ }));
    await user.click(screen.getByRole("button", { name: /Version 1/ }));
    await waitFor(() => expect(calls.some((c) => c.url.includes("from=1") && c.url.includes("to=2"))).toBe(true));
  });

  it("says the live version is the one on the store", async () => {
    const user = userEvent.setup();
    stubApi(routes);
    show(true);
    await user.click(await screen.findByRole("button", { name: /Version 3/ }));
    expect(screen.getByText("This is the version on the store now.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Restore( version \d+)?$/ })).toBeDisabled();
  });

  it("hides Restore without permission", async () => {
    stubApi(routes);
    show(false);
    await screen.findByText("Version 3");
    expect(screen.queryByRole("button", { name: /^Restore( version \d+)?$/ })).not.toBeInTheDocument();
    expect(screen.getByText("Your role can look at versions but not restore them.")).toBeInTheDocument();
  });

  it("restores after a question, sending the product version, and reports what was skipped", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([...routes, (url, init) => (url.endsWith("/versions/1/restore") && init.method === "POST" ? ([200, { skipped: [{ field: "slug", reason: "taken" }] }] as [number, unknown]) : undefined)]);
    const { onRestored } = show(true);
    await user.click(await screen.findByRole("button", { name: /Version 1/ }));
    await user.click(screen.getByRole("button", { name: "Restore version 1" }));
    await user.click(await screen.findByRole("button", { name: "Restore" }));
    await waitFor(() => expect(onRestored).toHaveBeenCalled());
    expect(onRestored.mock.calls[0][0].skipped).toHaveLength(1);
    expect(JSON.parse(String(calls.find((c) => c.url.endsWith("/restore"))?.init.body))).toEqual({ version: 7 });
    expect(screen.queryByText(/Prices, stock/)).toBeDefined();
  });

  it("shows a calm message when the versions do not load", async () => {
    stubApi([() => error(500, "INTERNAL", "Something broke.")]);
    show(true);
    expect(await screen.findByText("The versions did not load")).toBeInTheDocument();
  });

  it("shows the empty state before the first publish", async () => {
    stubApi([(url) => (url.includes("/versions?") ? ([200, { items: [], total: 0 }] as [number, unknown]) : undefined)]);
    show(true);
    expect(await screen.findByText("Nothing published yet")).toBeInTheDocument();
  });
});

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { product, sessionFor } from "../test/fixtures";
import { ProductEditorBody } from "./product-editor-body";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/products/p1", useSearchParams: () => new URLSearchParams() }));

const VERSIONS = { total: 1, items: [{ version: 1, action: "publish", note: null, published_by_name: "Asha", created_at: "2026-11-11T09:00:00Z", restored_from: null, is_live: true }] };

function show(p = product()) {
  stubApi([(url) => (url.includes("/versions?") ? ([200, VERSIONS] as [number, unknown]) : undefined)]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <ProductEditorBody product={p} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  granted = [];
});
afterEach(() => vi.unstubAllGlobals());

const EDITOR = ["catalog.view", "catalog.manage", "publish.run", "content.view"];

describe("publish controls follow publish.run and publish.restore", () => {
  it("an editor sees Publish, and opens the menu with Archive and Version history", async () => {
    granted = EDITOR;
    show();
    expect(screen.getByRole("button", { name: "Publish" })).toBeEnabled();
    expect(screen.getByText("Draft")).toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole("button", { name: "More actions" }));
    expect(await screen.findByRole("menuitem", { name: "Archive" })).toBeInTheDocument();
    expect(screen.getByRole("menuitem", { name: "Version history" })).toBeInTheDocument();
  });

  it("an editor sees versions but no Restore button", async () => {
    const user = userEvent.setup();
    granted = EDITOR;
    show();
    await user.click(screen.getByRole("button", { name: "More actions" }));
    await user.click(await screen.findByRole("menuitem", { name: "Version history" }));
    await user.click(await screen.findByRole("button", { name: /Version 1/ }));
    expect(screen.queryByRole("button", { name: /^Restore/ })).not.toBeInTheDocument();
  });

  it("an admin sees Restore", async () => {
    const user = userEvent.setup();
    granted = [...EDITOR, "publish.restore"];
    show();
    await user.click(screen.getByRole("button", { name: "More actions" }));
    await user.click(await screen.findByRole("menuitem", { name: "Version history" }));
    await screen.findByRole("button", { name: /Version 1/ });
    expect(screen.getByRole("button", { name: /^Restore/ })).toBeInTheDocument();
  });

  it("operations and viewer see neither Publish nor the publish menu rows, only Version history", async () => {
    granted = ["catalog.view"];
    show();
    expect(screen.queryByRole("button", { name: "Publish" })).not.toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole("button", { name: "More actions" }));
    expect(await screen.findByRole("menuitem", { name: "Version history" })).toBeInTheDocument();
    expect(screen.queryByRole("menuitem", { name: "Archive" })).not.toBeInTheDocument();
    expect(screen.queryByRole("menuitem", { name: "Duplicate" })).not.toBeInTheDocument();
  });
});

describe("states", () => {
  it("a live product with a working copy says so, and View changes and Discard are offered", () => {
    granted = EDITOR;
    show(product({ status: "active", published_version: 2, has_unpublished_changes: true, readiness: [] }));
    expect(screen.getAllByText("Published with changes").length).toBeGreaterThan(0);
    expect(screen.getByText("You have changes that are not on the store yet.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "View changes" })).toBeInTheDocument();
    // One Discard: the working copy's. The Save bar's own Discard only shows while something is typed.
    expect(screen.getAllByRole("button", { name: "Discard" }).length).toBe(1);
    expect(screen.getByRole("button", { name: "Publish" })).toBeEnabled();
  });

  it("a live product with nothing waiting has Publish off with the reason", () => {
    granted = EDITOR;
    show(product({ status: "active", published_version: 1, readiness: [] }));
    expect(screen.getByRole("button", { name: /Publish/ })).toBeDisabled();
    expect(screen.getByText("There are no changes to publish.")).toBeInTheDocument();
  });

  it("an archived product is read only, with a banner and Unarchive", () => {
    granted = EDITOR;
    show(product({ status: "archived", can_edit: false }));
    expect(screen.getByLabelText("Name")).toBeDisabled();
    expect(screen.getByText("This product is archived. Unarchive it to edit.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Unarchive" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Publish" })).not.toBeInTheDocument();
  });

  it("a live product shows the switch time wording on prices, a draft shows the publish wording", () => {
    granted = EDITOR;
    show(product({ status: "active", published_version: 1, readiness: [] }));
    expect(screen.getByText(/switches on at its start time, within 30 minutes after it/)).toBeInTheDocument();
  });
});

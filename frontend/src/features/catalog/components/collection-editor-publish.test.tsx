import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { stubApi, type Route } from "@/test/api-mock";

import { collectionSchema } from "../api/collection-schemas";
import { sessionFor } from "../test/fixtures";
import { CollectionEditorBody } from "./collection-editor-body";

let granted: string[] = [];
const push = vi.fn();
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: vi.fn() }), usePathname: () => "/collections/c1", useSearchParams: () => new URLSearchParams() }));

const collection = (over: Record<string, unknown> = {}) =>
  collectionSchema.parse({ id: "c1", name: "Hats", slug: "hats", status: "draft", description: "Felt hats.", version: 2, can_edit: true, readiness: [{ code: "NO_COVER", message: "Choose a cover picture.", section: "cover", level: "required" }], ...over });

function show(c = collection(), routes: Route[] = []) {
  stubApi(routes);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <CollectionEditorBody collection={c} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  granted = [];
});
afterEach(() => vi.unstubAllGlobals());

describe("the cover note", () => {
  it("says what the new store does with the cover, and without one", () => {
    granted = ["catalog.view", "catalog.manage"];
    show();
    expect(screen.getByText(/new store shows a plain mark on the collection's round button and leaves it out of Shop by category/)).toBeInTheDocument();
  });
  it("with a cover, says it fills the round button and the category card", () => {
    granted = ["catalog.view", "catalog.manage"];
    show(collection({ cover: { asset_id: "a1", thumb_url: "https://media.test/a1.webp", alt_text: "Felt hat" }, readiness: [] }));
    expect(screen.getByText(/this photo fills the collection's round button and its card in Shop by category/)).toBeInTheDocument();
  });
});

describe("collection publish controls", () => {
  it("an editor sees the Draft badge and Publish, which lists the missing cover", async () => {
    granted = ["catalog.view", "catalog.manage", "publish.run"];
    show();
    expect(screen.getByText("Draft")).toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole("button", { name: "Publish" }));
    expect(await screen.findByRole("link", { name: "Choose a cover picture." })).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "Publish" }).at(-1)).toBeDisabled();
  });
  it("a viewer sees neither Publish nor Delete, but can open Version history", async () => {
    granted = ["catalog.view"];
    show();
    expect(screen.queryByRole("button", { name: "Publish" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Delete" })).not.toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole("button", { name: "More actions" }));
    expect(await screen.findByRole("menuitem", { name: "Version history" })).toBeInTheDocument();
  });
  it("closes the delete question once the collection is gone, so Back never finds it open", async () => {
    granted = ["catalog.view", "catalog.manage"];
    const user = userEvent.setup();
    show(collection(), [(_, init) => (init.method === "DELETE" ? [204, null] : undefined)]);
    await user.click(screen.getByRole("button", { name: "Delete" }));
    await screen.findByText("Delete Hats?");
    await user.click(screen.getAllByRole("button", { name: "Delete" }).at(-1)!);
    await waitFor(() => expect(push).toHaveBeenCalledWith("/collections"));
    await waitFor(() => expect(screen.queryByText("Delete Hats?")).not.toBeInTheDocument());
  });
  it("a live collection with a working copy says Published with changes", () => {
    granted = ["catalog.view", "catalog.manage", "publish.run"];
    show(collection({ status: "active", published_version: 2, has_unpublished_changes: true, readiness: [] }));
    expect(screen.getAllByText("Published with changes").length).toBeGreaterThan(0);
    expect(screen.getByRole("button", { name: "View changes" })).toBeInTheDocument();
  });
  it("an archived collection is read only with Unarchive", () => {
    granted = ["catalog.view", "catalog.manage", "publish.run"];
    show(collection({ status: "archived", can_edit: false }));
    expect(screen.getByText("This collection is archived. Unarchive it to edit.")).toBeInTheDocument();
    expect(screen.getByLabelText("Name")).toBeDisabled();
    expect(screen.getByRole("button", { name: "Unarchive" })).toBeInTheDocument();
  });
});

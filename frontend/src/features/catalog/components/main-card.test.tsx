import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { product, sessionFor } from "../test/fixtures";
import { MainCard } from "./main-card";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));

const featured = (slug: string) => ({ id: "s_feat0001", type: "featured", hidden: false, product_slug: slug });
const site = (slug: string) => ({ home: {}, pages: { home: { sections: [{ id: "s_hero0001", type: "hero", hidden: false }, featured(slug)] }, list: [] }, draft_revision: 3, can_edit: true, has_unpublished_changes: true });
const LINKS = { items: [{ kind: "product", label: "Black Croc Leather Belt", href: "/products/black-croc-leather-belt" }, { kind: "product", label: "Classic Felt Hat", href: "/products/classic-felt-hat" }] };

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <MainCard product={product({ status: "active" })} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  granted = ["catalog.view", "content.view", "content.edit"];
});
afterEach(() => vi.unstubAllGlobals());

describe("MainCard", () => {
  it("names the piece it replaces, saves the home page under the revision read, and then says it is the main card", async () => {
    let now = site("black-croc-leather-belt");
    const { calls } = stubApi([
      (url, init) => {
        if (!url.endsWith("/v1/site/draft") || init.method !== "PUT") return undefined;
        now = site("classic-felt-hat");
        return [200, now];
      },
      (url) => (url.endsWith("/v1/site/links") ? [200, LINKS] : url.endsWith("/v1/site") ? [200, now] : undefined),
    ]);
    show();
    await userEvent.click(await screen.findByRole("button", { name: "Make it the main card" }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("It takes the place of Black Croc Leather Belt on the home page.");
    await userEvent.click(within(dialog).getByRole("button", { name: "Make it the main card" }));
    expect(await screen.findByText("The main card on the home page.")).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Shoppers see it once the site is published.");
    const put = calls.find((c) => c.init.method === "PUT");
    const body = JSON.parse(String(put?.init.body));
    expect(body.revision).toBe(3);
    expect(body.pages.home.sections[1]).toMatchObject({ type: "featured", product_slug: "classic-felt-hat" });
  });

  it("says plainly when the save is refused, and keeps the button", async () => {
    stubApi([
      (url, init) => (init.method === "PUT" ? error(409, "STALE", "Someone else saved the site.") : undefined),
      (url) => (url.endsWith("/v1/site/links") ? [200, LINKS] : url.endsWith("/v1/site") ? [200, site("black-croc-leather-belt")] : undefined),
    ]);
    show();
    await userEvent.click(await screen.findByRole("button", { name: "Make it the main card" }));
    await userEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Make it the main card" }));
    expect(await screen.findByText(/The main card did not change\. Someone else saved the site\./)).toHaveAttribute("role", "alert");
    expect(await screen.findByRole("button", { name: "Make it the main card" })).toBeEnabled();
  });

  it("points to Pages when another section of the home page is refused", async () => {
    stubApi([
      (url, init) => (init.method === "PUT" ? error(400, "VALIDATION", "Please check the highlighted fields.", { "pages.home.sections.0.headline": "Too long." }) : undefined),
      (url) => (url.endsWith("/v1/site/links") ? [200, LINKS] : url.endsWith("/v1/site") ? [200, site("black-croc-leather-belt")] : undefined),
    ]);
    show();
    await userEvent.click(await screen.findByRole("button", { name: "Make it the main card" }));
    await userEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Make it the main card" }));
    expect(await screen.findByText(/A section of the home page needs fixing first\. Open Pages/)).toBeInTheDocument();
  });

  it("never offers a piece that is not on the store", async () => {
    stubApi([(url) => (url.endsWith("/v1/site/links") ? [200, { items: [LINKS.items[0]] }] : url.endsWith("/v1/site") ? [200, site("black-croc-leather-belt")] : undefined)]);
    show();
    expect(await screen.findByText(/Once it is on the store, it can be the main card/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Make it the main card" })).toBeNull();
  });

  it("tells a role that may not change the home page why", async () => {
    granted = ["catalog.view", "content.view"];
    stubApi([(url) => (url.endsWith("/v1/site/links") ? [200, LINKS] : url.endsWith("/v1/site") ? [200, site("black-croc-leather-belt")] : undefined)]);
    show();
    expect(await screen.findByText("Only owners, admins and editors choose the main card on the home page.")).toBeInTheDocument();
  });
});

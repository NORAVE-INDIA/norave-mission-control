import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi } from "@/test/api-mock";
import { linksRoute, pickStorePage } from "@/test/store-link";

import { siteSchema, type Site } from "../api/schemas";
import { SiteEditor } from "./site-editor";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
// The Blinking Dot on the design card reads the news feed; these tests count calls to the server, so it stays quiet.
vi.mock("@/features/news/api/hooks", () => ({ useNews: () => ({ data: undefined }), useMarkSeen: () => ({ mutate: vi.fn() }) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/site", useSearchParams: () => new URLSearchParams() }));

function site(over: Record<string, unknown> = {}): Site {
  return siteSchema.parse({ seo: { title: "NORAVE", title_template: "%s | NORAVE", description: "" }, brand: { name: "NORAVE", tagline: "" }, home: { eyebrow: "", headline: "Boots made to last", body: "Hand finished.", cta: null, hero: null }, draft_revision: 3, published_version: 1, readiness: [], ...over });
}

function show(s: Site) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <SiteEditor site={s} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  granted = ["content.view", "content.edit", "publish.run"];
});
afterEach(() => vi.unstubAllGlobals());

describe("redirects", () => {
  it("adds a redirect, refuses a loop on Save, then saves the fixed list", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([linksRoute(), (url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, site()] : undefined)]);
    show(site());
    const card = screen.getByRole("region", { name: "Redirects" });
    expect(within(card).getByText(/No redirects/)).toBeInTheDocument();
    await user.click(within(card).getByRole("button", { name: "Add a redirect" }));
    await user.type(within(card).getByLabelText("Old address"), "/products/old-belt");
    // The old address is still a live piece here, so the picker offers it, and Save refuses the loop.
    await pickStorePage(user, within(card).getByLabelText("Now goes to"), "Old Belt");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await within(card).findByText("An address cannot lead to itself.")).toBeInTheDocument();
    expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(false);
    await pickStorePage(user, within(card).getByLabelText("Now goes to"), "Classic Leather Belt");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await vi.waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    const body = JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/draft"))?.init.body));
    expect(body.redirects).toEqual([{ from: "/products/old-belt", to: "/products/classic-leather-belt" }]);
  });

  it("removes a redirect", async () => {
    const user = userEvent.setup();
    stubApi([]);
    show(site({ redirects: [{ from: "/old", to: "/contact" }] }));
    const card = screen.getByRole("region", { name: "Redirects" });
    await user.click(within(card).getByRole("button", { name: "Remove the redirect from /old" }));
    expect(within(card).getByText(/No redirects/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save draft" })).toBeEnabled();
  });
});

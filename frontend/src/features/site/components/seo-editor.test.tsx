import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi } from "@/test/api-mock";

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

describe("search results", () => {
  it("previews the home page and a product page as search results list them", () => {
    stubApi([]);
    show(site());
    const preview = screen.getByTestId("seo-preview");
    expect(preview).toHaveTextContent("NORAVE");
    expect(preview).toHaveTextContent("Classic Leather Belt | NORAVE");
    expect(preview).toHaveTextContent("No description yet");
  });

  it("refuses a pattern without the page's place, then saves the corrected defaults", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, site()] : undefined)]);
    show(site());
    const card = screen.getByRole("region", { name: "Search results" });
    const pattern = within(card).getByLabelText("Page title pattern");
    await user.clear(pattern);
    await user.type(pattern, "NORAVE store");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await within(card).findByText("Put %s once where the page's own title goes, like %s | NORAVÉ.")).toBeInTheDocument();
    expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(false);
    await user.clear(pattern);
    await user.type(pattern, "%s · NORAVE");
    await user.type(within(card).getByLabelText("Description"), "Western wear made with care.");
    expect(screen.getByTestId("seo-preview")).toHaveTextContent("Classic Leather Belt · NORAVE");
    expect(screen.getByTestId("seo-preview")).toHaveTextContent("Western wear made with care.");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await vi.waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    const body = JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/draft"))?.init.body));
    expect(body.seo).toEqual({ title: "NORAVE", title_template: "%s · NORAVE", description: "Western wear made with care.", ai_training_off: false, feed_off: false });
  });

  it("turns a line break in the description into a space and hides the page preview for a broken pattern", async () => {
    const user = userEvent.setup();
    stubApi([]);
    show(site());
    const card = screen.getByRole("region", { name: "Search results" });
    const description = within(card).getByLabelText("Description");
    await user.type(description, "Hats and belts.{Enter}Made with care.");
    expect(description).toHaveValue("Hats and belts. Made with care.");
    const pattern = within(card).getByLabelText("Page title pattern");
    await user.clear(pattern);
    await user.type(pattern, "%s - %s");
    expect(screen.getByTestId("seo-preview")).toHaveTextContent("Put %s once in the page title pattern");
    expect(screen.getByTestId("seo-preview")).not.toHaveTextContent("Classic Leather Belt");
  });

  it("lets an owner or admin close the store to AI training crawlers, and tells an editor who may", async () => {
    stubApi([]);
    show(site());
    const card = screen.getByRole("region", { name: "Search results" });
    expect(within(card).getByRole("switch", { name: "Let AI companies learn from the store" })).toHaveAttribute("aria-disabled", "true");
    expect(within(card).getAllByText("Owners and admins change the AI and Google feed settings.")).toHaveLength(2);
    expect(within(card).getByRole("switch", { name: "Share the products with Google Shopping" })).toHaveAttribute("aria-disabled", "true");
  });

  it("saves the AI training switch for an owner", async () => {
    granted = ["content.view", "content.edit", "publish.run", "ai.manage"];
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, site()] : undefined)]);
    show(site());
    const card = screen.getByRole("region", { name: "Search results" });
    const training = within(card).getByRole("switch", { name: "Let AI companies learn from the store" });
    expect(training).toBeChecked();
    await user.click(training);
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await vi.waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    const body = JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/draft"))?.init.body));
    expect(body.seo.ai_training_off).toBe(true);
  });
});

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

describe("fonts", () => {
  it("starts on the house fonts with nothing to reset", () => {
    stubApi([]);
    show(site());
    const card = screen.getByRole("region", { name: "Fonts" });
    expect(within(card).getByRole("radio", { name: /House style/ })).toBeChecked();
    expect(within(card).getByRole("radio", { name: /^Inter/ })).toBeChecked();
    expect(within(card).getByRole("button", { name: "Reset to default" })).toBeDisabled();
  });

  it("picks fonts by keyboard, previews them and saves them", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, site({ fonts: { heading: "playfair", body: "manrope" } })] : undefined)]);
    show(site());
    const card = screen.getByRole("region", { name: "Fonts" });
    await user.click(within(card).getByRole("radio", { name: /Playfair Display/ }));
    await user.click(within(card).getByRole("radio", { name: /^Manrope/ }));
    const preview = screen.getByTestId("site-previews");
    expect(preview.style.getPropertyValue("--font-display")).toContain("Playfair Display");
    expect(preview.style.getPropertyValue("--font-headline")).toContain("Playfair Display");
    expect(preview.style.getPropertyValue("--font-body")).toContain("Manrope");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await vi.waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    const body = JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/draft"))?.init.body));
    expect(body.fonts).toEqual({ heading: "playfair", body: "manrope" });
  });

  it("goes back to the house fonts with Reset to default", async () => {
    const user = userEvent.setup();
    stubApi([]);
    show(site({ fonts: { heading: "eb-garamond", body: "dm-sans" } }));
    const card = screen.getByRole("region", { name: "Fonts" });
    expect(within(card).getByRole("radio", { name: /EB Garamond/ })).toBeChecked();
    await user.click(within(card).getByRole("button", { name: "Reset to default" }));
    expect(within(card).getByRole("radio", { name: /House style/ })).toBeChecked();
    expect(within(card).getByRole("radio", { name: /^Inter/ })).toBeChecked();
    expect(screen.getByRole("button", { name: "Save draft" })).toBeEnabled();
  });
});

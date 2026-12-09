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

describe("greys", () => {
  it("starts on neutral with nothing to reset and no preview override", () => {
    stubApi([]);
    show(site());
    const card = screen.getByRole("region", { name: "Greys" });
    expect(within(card).getByRole("radio", { name: /^Neutral/ })).toBeChecked();
    expect(within(card).getByRole("button", { name: "Reset to default" })).toBeDisabled();
    expect(document.querySelector("style")?.textContent ?? "").not.toContain("[data-site-previews]");
  });

  it("picks warm by keyboard, shows it in the previews only and saves it", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, site({ theme: { greys: "warm" } })] : undefined)]);
    show(site());
    const card = screen.getByRole("region", { name: "Greys" });
    within(card).getByRole("radio", { name: /^Neutral/ }).focus();
    await user.keyboard("{ArrowRight}");
    expect(within(card).getByRole("radio", { name: /^Warm/ })).toBeChecked();
    const css = [...document.querySelectorAll("style")].map((s) => s.textContent).join("");
    expect(css).toContain("[data-site-previews]{--brand-grey:#7d776f;");
    expect(css).toContain(':root[data-theme="dark"] [data-site-previews]{--brand-grey:#948c82;');
    expect(screen.getByTestId("site-previews")).toHaveAttribute("data-site-previews");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await vi.waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    const sent = JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/draft"))?.init.body));
    expect(sent.theme).toEqual({ greys: "warm", accent: "red" });
  });

  it("goes back to neutral with Reset to default", async () => {
    const user = userEvent.setup();
    stubApi([]);
    show(site({ theme: { greys: "cool" } }));
    const card = screen.getByRole("region", { name: "Greys" });
    expect(within(card).getByRole("radio", { name: /^Cool/ })).toBeChecked();
    await user.click(within(card).getByRole("button", { name: "Reset to default" }));
    expect(within(card).getByRole("radio", { name: /^Neutral/ })).toBeChecked();
    expect(screen.getByRole("button", { name: "Save draft" })).toBeEnabled();
  });

  it("shows a refusal from the server under the greys", async () => {
    const user = userEvent.setup();
    stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [422, { error: { code: "VALIDATION", message: "Check the fields.", fields: { "theme.greys": "Pick one of the grey sets in the list." } } }] : undefined)]);
    show(site());
    await user.click(within(screen.getByRole("region", { name: "Greys" })).getByRole("radio", { name: /^Cool/ }));
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await within(screen.getByRole("region", { name: "Greys" })).findByText("Pick one of the grey sets in the list.")).toBeInTheDocument();
  });

  it("cannot be changed without edit rights", () => {
    granted = ["content.view"];
    stubApi([]);
    show(site());
    for (const r of within(screen.getByRole("region", { name: "Greys" })).getAllByRole("radio")) expect(r).toBeDisabled();
  });
});

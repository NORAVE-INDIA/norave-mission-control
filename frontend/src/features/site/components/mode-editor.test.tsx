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

describe("store mode", () => {
  it("starts open with nothing to preview", () => {
    stubApi([]);
    show(site());
    const card = screen.getByRole("region", { name: "Store mode" });
    expect(within(card).getByRole("radio", { name: "Open" })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByTestId("mode-preview")).toHaveTextContent("The store is open");
  });

  it("asks for a headline before closing the store, previews the page, then saves it", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, site()] : undefined)]);
    show(site());
    const card = screen.getByRole("region", { name: "Store mode" });
    await user.click(within(card).getByRole("radio", { name: "Back shortly" }));
    // A screen reader hears each field's formatting buttons by its name, said once.
    expect(within(card).getByRole("group", { name: "Formatting for the closed page headline" })).toBeInTheDocument();
    expect(within(card).getByRole("group", { name: "Formatting for the closed page message" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await within(card).findByText("Write the headline shoppers see while the store is closed.")).toBeInTheDocument();
    expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(false);
    await user.type(within(card).getByLabelText("Closed page headline"), "We are polishing the **leather**");
    const preview = screen.getByTestId("mode-preview");
    expect(preview).toHaveTextContent("Back shortly");
    expect(within(preview).getByText("leather").tagName).toBe("STRONG");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await vi.waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    const body = JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/draft"))?.init.body));
    expect(body.mode).toEqual({ state: "maintenance", title: "We are polishing the **leather**", body: "" });
  });
});

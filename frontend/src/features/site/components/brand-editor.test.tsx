import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { error, stubApi } from "@/test/api-mock";

import { siteSchema, type Site } from "../api/schemas";
import { SiteEditor } from "./site-editor";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
// The Blinking Dot on the design card reads the news feed; these tests count calls to the server, so it stays quiet.
vi.mock("@/features/news/api/hooks", () => ({ useNews: () => ({ data: undefined }), useMarkSeen: () => ({ mutate: vi.fn() }) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/site", useSearchParams: () => new URLSearchParams() }));

function site(over: Record<string, unknown> = {}): Site {
  return siteSchema.parse({ seo: { title: "NORAVE", title_template: "%s | NORAVE", description: "" }, brand: { name: "NORAVE", tagline: "ESTD 2026" }, home: { eyebrow: "", headline: "Boots made to last", body: "Hand finished.", cta: null, hero: null }, draft_revision: 3, published_version: 1, readiness: [], ...over });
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

describe("brand and contact", () => {
  it("shows the name and line in the previews, and no contact page while nothing is filled in", () => {
    stubApi([]);
    show(site());
    expect(within(screen.getByRole("region", { name: "Brand" })).getByLabelText("Store name")).toHaveValue("NORAVE");
    expect(screen.getByTestId("brand-preview")).toHaveTextContent("NORAVEESTD 2026");
    expect(screen.getByTestId("contact-preview")).toHaveTextContent("No contact page yet");
  });

  it("fills in customer care and the officer, previews them and saves them", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, site()] : undefined)]);
    show(site());
    const card = screen.getByRole("region", { name: "Contact" });
    const care = within(card).getByRole("group", { name: "Customer care" });
    const officer = within(card).getByRole("group", { name: "Grievance officer" });
    await user.type(within(care).getByLabelText("Email"), "care@example.com");
    await user.type(within(care).getByLabelText("Phone"), "+91 98765  43210");
    await user.type(within(officer).getByLabelText("Name"), "Asha Rao");
    // A half filled officer is not nagged about while typing, only when saving.
    expect(within(officer).queryByRole("alert")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await within(officer).findByText("Add the grievance officer's designation, or clear the officer.")).toBeInTheDocument();
    await user.type(within(officer).getByLabelText("Designation"), "Proprietor");
    await user.type(within(officer).getByLabelText("Email"), "grievance@example.com");
    expect(screen.getByTestId("contact-preview")).toHaveTextContent("care@example.com");
    expect(screen.getByTestId("contact-preview")).toHaveTextContent("Asha Rao");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    const body = JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/draft"))?.init.body));
    expect(body.brand).toEqual({ name: "NORAVE", tagline: "ESTD 2026" });
    expect(body.contact).toEqual({ email: "care@example.com", phone: "+91 98765 43210", hours: "", grievance: { name: "Asha Rao", designation: "Proprietor", email: "grievance@example.com", phone: "" } });
  });

  it("puts a refusal from the server on its field", async () => {
    const user = userEvent.setup();
    stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? error(400, "VALIDATION", "Please check the highlighted fields.", { "brand.tagline": "Keep the line to 40 characters or fewer." }) : undefined)]);
    show(site());
    await user.type(screen.getByLabelText("Line under the name"), "!");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await screen.findByText("Keep the line to 40 characters or fewer.")).toBeInTheDocument();
  });

  it("jumps from the readiness advice to the field that fixes it", async () => {
    const user = userEvent.setup();
    Element.prototype.scrollIntoView = vi.fn();
    stubApi([]);
    show(site({ readiness: [{ code: "NO_GRIEVANCE_OFFICER", message: "Add the grievance officer's email. The e-commerce rules ask for one before you sell.", section: "contact", level: "warning" }] }));
    await user.click(screen.getByRole("link", { name: /Add the grievance officer's email/ }));
    expect(within(screen.getByRole("group", { name: "Grievance officer" })).getByLabelText("Email")).toHaveFocus();
  });
});

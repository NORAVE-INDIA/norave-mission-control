import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi } from "@/test/api-mock";

import { LeadsView } from "./leads-view";

vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor("leads.view", "leads.manage") }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/leads", useSearchParams: () => new URLSearchParams() }));
afterEach(() => vi.unstubAllGlobals());

const lead = { id: "l1", kind: "supplier", name: "Agra Leather Works", phone: "98765 43210", source: "places", status: "new", created_at: "2026-12-01T10:00:00Z", updated_at: "2026-12-01T10:00:00Z" };

describe("LeadsView", () => {
  it("opens a lead from its name, so a phone card and a keyboard reach it too", async () => {
    stubApi([
      (url) => (url.includes("/v1/leads/summary") ? [200, { connected: false, total: 1, by_status: { new: 1 } }] : undefined),
      (url) => (url.includes("/v1/leads?") ? [200, { items: [lead], total: 1, page: 1, size: 20 }] : undefined),
    ]);
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <LeadsView />
      </QueryClientProvider>,
    );
    const names = await screen.findAllByRole("button", { name: /Agra Leather Works/ });
    // One in the table and one card for phones, both buttons.
    expect(names.length).toBe(2);
    await userEvent.click(names[1]);
    expect(await screen.findByRole("dialog", { name: "Agra Leather Works" })).toBeInTheDocument();
  });
});

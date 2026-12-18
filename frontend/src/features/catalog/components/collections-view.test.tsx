import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { sessionFor } from "../test/fixtures";
import { CollectionsView } from "./collections-view";

vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor("catalog.view") }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/collections", useSearchParams: () => new URLSearchParams("") }));

const row = (id: string, name: string, status: string, product_count: number, live_count: number) => ({ id, name, slug: id, status, position: 0, product_count, live_count, updated_at: "2026-12-18T00:00:00Z" });

afterEach(() => vi.unstubAllGlobals());

describe("CollectionsView", () => {
  it("shows each category's real state and how many of its products are live (E3b)", async () => {
    stubApi([(url) => (url.includes("/v1/collections") ? [200, { items: [row("c1", "Boots", "active", 6, 4), row("c2", "Belts", "draft", 2, 0)] }] : undefined)]);
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <CollectionsView />
      </QueryClientProvider>,
    );
    expect(await screen.findByText("6 products, 4 live")).toBeInTheDocument();
    expect(screen.getByText("2 products, none live yet")).toBeInTheDocument();
    // A published category says so; only the draft one says Draft.
    expect(screen.getByText("Published")).toBeInTheDocument();
    expect(screen.getAllByText("Draft")).toHaveLength(1);
  });
});

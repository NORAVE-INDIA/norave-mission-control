import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { CircleHelp, Globe, Keyboard } from "lucide-react";
import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi } from "@/test/api-mock";

import type { LeftBag } from "../api/schemas";
import { BagsLeftView, piecesText } from "./bags-left-view";
import { sourceIcon } from "./visit-parts";

let granted: string[] = ["analytics.view"];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/bags-left", useSearchParams: () => new URLSearchParams() }));

const bag = (over: Partial<LeftBag> = {}): LeftBag => ({
  id: "b1",
  updated_at: "2026-11-15T09:00:00Z",
  signed_in: false,
  person_id: null,
  source: "Instagram",
  city: "Pune",
  device: "phone",
  pieces: 3,
  value_paise: 699800,
  lines: [
    { name: "Ranch Hat", size: "M", colour: "", quantity: 2, price_paise: 349900 },
    { name: "A piece no longer on the store", size: "", colour: "", quantity: 1, price_paise: null },
  ],
  ...over,
});

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <BagsLeftView />
    </QueryClientProvider>,
  );
}

afterEach(() => {
  vi.unstubAllGlobals();
  granted = ["analytics.view"];
});

describe("Bags left behind", () => {
  it("leads with the totals and lists each bag's pieces, value and where it came from", async () => {
    stubApi([(url) => (url.includes("/v1/analytics/bags-left") ? [200, { bags: [bag()], count: 1, pieces: 3, value_paise: 699800 }] : undefined)]);
    show();
    expect(await screen.findAllByText("2 × Ranch Hat (M), A piece no longer on the store")).not.toHaveLength(0);
    expect(screen.getAllByText("₹6,998").length).toBeGreaterThan(0);
    expect(screen.getByText("Bags")).toBeInTheDocument();
    expect(screen.getAllByText("Instagram").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Pune").length).toBeGreaterThan(0);
    expect(screen.queryByText(/Showing the newest/)).toBeNull();
  });

  it("counts every bag in the totals and pages the list instead of cutting it", async () => {
    stubApi([(url) => (url.includes("/v1/analytics/bags-left") ? [200, { bags: [bag()], page: 1, size: 20, count: 340, pieces: 512, value_paise: 99999900 }] : undefined)]);
    show();
    expect(await screen.findByText("340", undefined, { timeout: 3000 })).toBeInTheDocument();
    expect(screen.queryByText(/Showing the newest/)).not.toBeInTheDocument();
  });

  it("says plainly when there are none", async () => {
    stubApi([(url) => (url.includes("/v1/analytics/bags-left") ? [200, { bags: [], count: 0, pieces: 0, value_paise: 0 }] : undefined)]);
    show();
    expect(await screen.findByText("No bags left behind")).toBeInTheDocument();
  });

  it("writes pieces and places in plain words", () => {
    expect(piecesText(bag({ lines: [{ name: "Belt", size: "32", colour: "Tan", quantity: 1, price_paise: 1 }] }))).toBe("Belt (32, Tan)");
  });

  it("gives where a bag came from its icon, by code or by words (E10c)", () => {
    expect(sourceIcon("a typed address")).toBe(Keyboard);
    expect(sourceIcon("direct")).toBe(Keyboard);
    expect(sourceIcon("Spring sale")).toBe(Globe);
    expect(sourceIcon("")).toBe(CircleHelp);
  });

  it("marks an account's bag Signed in and opens the person for roles that may see People", async () => {
    granted = ["analytics.view", "people.view"];
    const person = "11111111-1111-4111-8111-111111111111";
    stubApi([(url) => (url.includes("/v1/analytics/bags-left") ? [200, { bags: [bag({ signed_in: true, person_id: person }), bag({ id: "b2" })], count: 2, pieces: 6, value_paise: 1 }] : undefined)]);
    show();
    expect((await screen.findAllByText("Signed in")).length).toBeGreaterThan(0);
    expect(screen.getAllByRole("link", { name: "See the person" })[0]).toHaveAttribute("href", `/people?open=${person}`);
    expect(screen.getAllByText("Guest").length).toBeGreaterThan(0);
    expect(screen.queryByText(/Only owners, admins and operations open the person/)).toBeNull();
  });

  it("shows the mark without the person to other roles, and says why", async () => {
    stubApi([(url) => (url.includes("/v1/analytics/bags-left") ? [200, { bags: [bag({ signed_in: true })], count: 1, pieces: 3, value_paise: 1 }] : undefined)]);
    show();
    expect((await screen.findAllByText("Signed in")).length).toBeGreaterThan(0);
    expect(screen.queryByRole("link", { name: "See the person" })).toBeNull();
    expect(screen.getByText(/Only owners, admins and operations open the person/)).toBeInTheDocument();
  });
});


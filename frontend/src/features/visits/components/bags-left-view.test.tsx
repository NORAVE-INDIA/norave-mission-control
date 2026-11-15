import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import type { LeftBag } from "../api/schemas";
import { BagsLeftView, fromText, piecesText } from "./bags-left-view";

const bag = (over: Partial<LeftBag> = {}): LeftBag => ({
  id: "b1",
  updated_at: "2026-11-15T09:00:00Z",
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

afterEach(() => vi.unstubAllGlobals());

describe("Bags left behind", () => {
  it("leads with the totals and lists each bag's pieces, value and where it came from", async () => {
    stubApi([(url) => (url.includes("/v1/analytics/bags-left") ? [200, { bags: [bag()], count: 1, pieces: 3, value_paise: 699800 }] : undefined)]);
    show();
    expect(await screen.findAllByText("2 × Ranch Hat (M), A piece no longer on the store")).not.toHaveLength(0);
    expect(screen.getAllByText("₹6,998").length).toBeGreaterThan(0);
    expect(screen.getByText("Bags")).toBeInTheDocument();
    expect(screen.getAllByText("Instagram, Pune, phone").length).toBeGreaterThan(0);
    expect(screen.queryByText(/Showing the newest/)).toBeNull();
  });

  it("counts every bag in the totals and says when the list shows only the newest", async () => {
    stubApi([(url) => (url.includes("/v1/analytics/bags-left") ? [200, { bags: [bag()], count: 340, pieces: 512, value_paise: 99999900 }] : undefined)]);
    show();
    expect(await screen.findByText("Showing the newest 1 of 340 bags. The totals above count them all.")).toBeInTheDocument();
    expect(screen.getByText("340")).toBeInTheDocument();
  });

  it("says plainly when there are none", async () => {
    stubApi([(url) => (url.includes("/v1/analytics/bags-left") ? [200, { bags: [], count: 0, pieces: 0, value_paise: 0 }] : undefined)]);
    show();
    expect(await screen.findByText("No bags left behind")).toBeInTheDocument();
  });

  it("writes pieces and places in plain words", () => {
    expect(piecesText(bag({ lines: [{ name: "Belt", size: "32", colour: "Tan", quantity: 1, price_paise: 1 }] }))).toBe("Belt (32, Tan)");
    expect(fromText(bag({ source: "", city: "", device: "" }))).toBe("Not known");
    expect(fromText(bag({ source: "a typed address", city: "", device: "" }))).toBe("A typed address");
  });
});

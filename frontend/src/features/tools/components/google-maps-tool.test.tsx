import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { GoogleMapsTool } from "./google-maps-tool";

function show() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(<QueryClientProvider client={client}><GoogleMapsTool /></QueryClientProvider>);
  return client;
}

describe("Google Maps in Tools", () => {
  it("keeps an open search and its input when an availability refetch fails", async () => {
    let failed = false;
    stubApi([
      (url) => url.endsWith("/v1/leads/summary") ? failed ? error(503, "UNAVAILABLE", "Please try again.") : [200, { connected: false, scraper: true, total: 0, by_status: {} }] : undefined,
      (url) => url.endsWith("/v1/leads/scrape") ? [200, { running: false, queries: [], places: [] }] : undefined,
    ]);
    const client = show();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Google Maps scraper" }));
    await user.type(screen.getByLabelText("Searches, one a line (up to 5)"), "leather suppliers");
    failed = true;
    await act(async () => { await client.invalidateQueries({ queryKey: ["leads", "summary"] }); });
    expect(await screen.findByText("Please try again.")).toBeInTheDocument();
    expect(screen.getByRole("dialog", { name: "Search Google Maps" })).toBeInTheDocument();
    expect(screen.getByLabelText("Searches, one a line (up to 5)")).toHaveValue("leather suppliers");
  });

  it("explains an unavailable scraper and gives a way to Leads", async () => {
    stubApi([(url) => url.endsWith("/v1/leads/summary") ? [200, { connected: false, scraper: false, total: 0, by_status: {} }] : undefined]);
    show();
    expect(await screen.findByRole("button", { name: "Google Maps scraper" })).toBeDisabled();
    expect(screen.getByRole("link", { name: "Open Leads" })).toHaveAttribute("href", "/leads");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
});

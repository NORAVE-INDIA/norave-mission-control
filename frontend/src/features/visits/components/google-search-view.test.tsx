import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { GoogleSearchView } from "./google-search-view";

let role = "owner";
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: (p: string) => p !== "integrations.manage" || role === "owner" }) }));
let query = "";
vi.mock("next/navigation", () => ({ usePathname: () => "/google-search", useSearchParams: () => new URLSearchParams(query) }));

const row = (key: string, over = {}) => ({ key, name: key, clicks: 2, shown: 40, place: 3.44, ...over });
const answer = (over = {}) => ({
  connected: true, since: "2026-12-01", through: "2026-12-21", read_at: "2026-12-24T03:00:00Z", problem: "", clicks: 12, shown: 340, place: 8.26, by_name: 100, by_need: 40, private: 200,
  days: [{ day: "2026-12-20", clicks: 5, shown: 140, ai_shown: 3 }, { day: "2026-12-21", clicks: 7, shown: 200, ai_shown: 0 }],
  searches: [row("felt cowboy hat")], pages: [row("/products/ranch-hat", { name: "The Ranch Hat" }), row("help.store.example/x")],
  ...over,
});

function show(reply: unknown, status = 200) {
  const api = stubApi([(url) => (url.includes("/v1/analytics/google-search") ? [status, reply] : undefined)]);
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}><GoogleSearchView /></QueryClientProvider>);
  return api;
}

beforeEach(() => {
  role = "owner";
  query = "from=2026-12-01&to=2026-12-24";
  window.history.replaceState(null, "", "/google-search");
});
afterEach(() => vi.unstubAllGlobals());

describe("Google search", () => {
  it("shows the numbers, each opening where it comes from", async () => {
    show(answer());
    expect(await screen.findByText("8.3")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Clicks to the store/ })).toHaveAttribute("href", "/visitors?source=google&from=2026-12-01&to=2026-12-24");
    expect(screen.getByRole("link", { name: "Visits from AI assistants" })).toBeInTheDocument();
    expect(screen.getByText(/Ready up to 21 Dec 2026/)).toBeInTheDocument();
    const table = await screen.findByRole("table", { name: "Searches people typed" });
    expect(within(table).getByRole("link", { name: /felt cowboy hat/ })).toHaveAttribute("href", "https://www.google.com/search?q=felt+cowboy+hat");
  });

  it("lists the pages, linking only the store's own", async () => {
    query += "&show=pages";
    show(answer());
    const table = await screen.findByRole("table", { name: "Pages Google showed" });
    expect(within(table).getByRole("link", { name: /The Ranch Hat/ })).toHaveAttribute("href", expect.stringMatching(/\/products\/ranch-hat$/));
    expect(within(table).getByText("help.store.example/x").closest("a")).toBeNull();
  });

  it("leaves the AI answers out when Google did not send them", async () => {
    show(answer({ days: [{ day: "2026-12-20", clicks: 5, shown: 140, ai_shown: null }, { day: "2026-12-21", clicks: 7, shown: 200, ai_shown: null }] }));
    await screen.findByText("8.3");
    expect(screen.queryByText("Shown in AI answers")).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Visits from AI assistants" })).not.toBeInTheDocument();
  });

  it("sends the owner to Integrations when nothing is connected, and tells the rest who can", async () => {
    const none = answer({ connected: false, through: "", days: [], searches: [], pages: [], shown: 0 });
    show(none);
    expect(await screen.findByRole("link", { name: "Open Integrations" })).toHaveAttribute("href", "/integrations");
    role = "viewer";
    show(none);
    expect(await screen.findByText(/Only the owner changes integration keys/)).toBeInTheDocument();
  });

  it("says why the numbers stopped and keeps the old ones", async () => {
    show(answer({ problem: "Google refused the saved key." }));
    expect(await screen.findByText("Google refused the saved key.")).toBeInTheDocument();
    expect(screen.getByText("8.3")).toBeInTheDocument();
  });

  it("says the numbers stopped once the key is gone, not the old key's problem", async () => {
    show(answer({ connected: false, problem: "Google refused the saved key." }));
    expect(await screen.findByText(/Google is no longer connected/)).toBeInTheDocument();
    expect(screen.queryByText("Google refused the saved key.")).not.toBeInTheDocument();
  });

  it("offers the newest counted days when the chosen ones are not counted yet", async () => {
    query = "from=2026-12-23&to=2026-12-24";
    show(answer({ days: [], shown: 0, clicks: 0 }));
    await userEvent.click(await screen.findByRole("button", { name: "Show the newest 30 days" }));
    expect(screen.getByText("Google's numbers run from 1 Dec 2026 to 21 Dec 2026.")).toBeInTheDocument();
    expect(window.location.search).toBe("?from=2026-11-22&to=2026-12-21");
  });

  it("gives a way back from days the server refuses", async () => {
    show((error(422, "VALIDATION", "Check the days.", { to: "Choose 6 months or less." }) as [number, unknown])[1], 422);
    expect(await screen.findByText("Choose 6 months or less.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Show the last 7 days" }));
    expect(window.location.search).toMatch(/^\?from=.+&to=.+/);
  });
});

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { error, stubApi } from "@/test/api-mock";

import { SeasonResultCard } from "./season-result-card";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));

const christmas = { look: "christmas", running: false, from: "2026-12-24", to: "2026-12-31", days: 8, visits: 80, products: 28, bags: 4, lights_off: 3, before: { from: "2026-12-16", to: "2026-12-23", days: 8, visits: 40, products: 10, bags: 1 } };
const newYear = { look: "new_year", running: true, from: "2027-01-01", to: "2027-01-02", days: 2, visits: 30, products: 12, bags: 3, lights_off: 0, before: null };
const days = [{ day: "2026-12-23", look: "", visits: 5 }, { day: "2026-12-24", look: "christmas", visits: 12 }, { day: "2026-12-30", look: "christmas", visits: 7 }, { day: "2027-01-01", look: "new_year", visits: 9 }, { day: "2027-01-02", look: "new_year", visits: 21 }];
const midnight = { from: "2026-12-31", to: "2027-01-02", seen: 5, skipped: 2 };

function show(...answers: [number, unknown][]) {
  let i = 0;
  const { calls } = stubApi([(url) => (url.endsWith("/v1/analytics/season") ? answers[Math.min(i++, answers.length - 1)] : undefined)]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <SeasonResultCard />
    </QueryClientProvider>,
  );
  return calls;
}

beforeEach(() => { granted = ["analytics.view"]; });
afterEach(() => vi.unstubAllGlobals());

describe("What it did (W6)", () => {
  it("shows the look on now beside the days before, and every number opens its list", async () => {
    show([200, { looks: [christmas, newYear], midnight, days }]);
    expect(await screen.findByRole("radio", { name: "New Year" })).toBeChecked();
    expect(screen.getByText(/^1 to 2 Jan so far\. Nobody came/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /^Visits/ })).toHaveAttribute("href", "/visitors?from=2027-01-01&to=2027-01-02");
    expect(screen.getByRole("link", { name: /^Opened a product/ })).toHaveAttribute("href", "/funnel?from=2027-01-01&to=2027-01-02");
    expect(screen.getByText("15 a day")).toBeInTheDocument();
    expect(screen.getByText("No one switched the lights off.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "5 visits saw midnight through" })).toHaveAttribute("href", "/visitors?from=2026-12-31&to=2027-01-02&did=midnight_seen");
    expect(screen.getByRole("link", { name: "2 visits ended it early" })).toHaveAttribute("href", "/visitors?from=2026-12-31&to=2027-01-02&did=midnight_skipped");
    expect(screen.getByRole("figure", { name: /^Visits each day/ })).toBeInTheDocument();

    await userEvent.click(screen.getByRole("radio", { name: "Christmas" }));
    expect(await screen.findByText("24 to 31 Dec, beside 16 to 23 Dec")).toBeInTheDocument();
    expect(screen.getByText("10 a day, 5 a day before")).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: "3 visits switched the lights off" })).toHaveAttribute("href", "/visitors?from=2026-12-24&to=2026-12-31&did=lights_off");
    await waitFor(() => expect(screen.queryByRole("link", { name: /midnight/ })).not.toBeInTheDocument());
  });

  it("offers no switch with one look", async () => {
    show([200, { looks: [christmas], midnight: null, days }]);
    expect(await screen.findByText("24 to 31 Dec, beside 16 to 23 Dec")).toBeInTheDocument();
    expect(screen.queryByRole("radio")).not.toBeInTheDocument();
    expect(screen.getByRole("figure")).toBeInTheDocument();
  });

  it("leaves the chart out while there are only a few days", async () => {
    show([200, { looks: [christmas], midnight: null, days: days.slice(0, 4) }]);
    expect(await screen.findByText("24 to 31 Dec, beside 16 to 23 Dec")).toBeInTheDocument();
    expect(screen.queryByRole("figure")).not.toBeInTheDocument();
  });

  it("says when it starts counting, before any look has run", async () => {
    show([200, { looks: [], midnight: null, days: [] }]);
    expect(await screen.findByText("Nothing to show yet")).toBeInTheDocument();
  });

  it("offers Try again when it does not load", async () => {
    show(error(500, "INTERNAL", "Something went wrong."), [200, { looks: [christmas], midnight: null, days }]);
    await userEvent.click(await screen.findByRole("button", { name: "Try again" }));
    expect(await screen.findByText("24 to 31 Dec, beside 16 to 23 Dec")).toBeInTheDocument();
  });

  it("stays away, and asks nothing, for someone who may not see visits", () => {
    granted = [];
    const calls = show([200, { looks: [christmas], midnight: null, days }]);
    expect(screen.queryByRole("region", { name: "What it did" })).not.toBeInTheDocument();
    expect(calls).toHaveLength(0);
  });
});

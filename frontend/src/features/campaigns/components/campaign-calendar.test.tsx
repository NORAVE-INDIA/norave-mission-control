import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi, type Reply } from "@/test/api-mock";

import { CampaignCalendar, daysOf } from "./campaign-calendar";

const month = {
  month: "2026-12",
  campaigns: [
    { id: "a", title: "Winter Barn", code: "winter", state: "live", starts_on: "2026-12-05", ends_on: "2026-12-07" },
    { id: "b", title: "One Day", code: "one", state: "scheduled", starts_on: "2026-12-20", ends_on: null },
  ],
  // 6:30 PM UTC on the 9th is already the 10th, 12:00 AM, in IST.
  emails: [{ id: "e", campaign_id: "a", campaign_title: "Winter Barn", subject: "Last days", state: "scheduled", at: "2026-12-09T18:30:00Z" }],
};

function show(routes: ((url: string, init: RequestInit) => Reply | undefined)[], onMonth = vi.fn()) {
  const api = stubApi(routes);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <CampaignCalendar month="2026-12" onMonth={onMonth} />
    </QueryClientProvider>,
  );
  return api;
}

const calendarOf = (m = month): Reply => [200, m];
const linkOff: Reply = [200, { on: false, made_at: null, read_at: null }];

afterEach(() => vi.unstubAllGlobals());

describe("daysOf", () => {
  it("puts each campaign on every day it runs and each email on its IST day", () => {
    const days = daysOf("2026-12", month as Parameters<typeof daysOf>[1]);
    expect(days).toHaveLength(31);
    const titles = (d: number) => days[d - 1].campaigns.map((c) => c.title);
    expect(titles(4)).toEqual([]);
    expect(titles(5)).toEqual(["Winter Barn"]);
    expect(titles(7)).toEqual(["Winter Barn"]);
    expect(titles(8)).toEqual([]);
    expect(titles(20)).toEqual(["One Day"]);
    expect(days[9].emails.map((e) => e.subject)).toEqual(["Last days"]);
    expect(days[8].emails).toEqual([]);
    expect(daysOf("2027-02", undefined)).toHaveLength(28);
  });
});

describe("CampaignCalendar", () => {
  it("shows the month with campaign and email links to their campaign, and steps months", async () => {
    const onMonth = vi.fn();
    show([(url) => (url.includes("/calendar/link") ? linkOff : url.includes("/v1/campaigns/calendar") ? calendarOf() : undefined)], onMonth);
    expect(screen.getAllByLabelText("Loading").length).toBeGreaterThan(0);
    const grid = (await screen.findAllByRole("list", { name: "December 2026" }))[0];
    const links = within(grid).getAllByRole("link", { name: /Winter Barn/ });
    expect(links).toHaveLength(4); // three days and the email
    expect(links[0]).toHaveAttribute("href", "/campaigns/a");
    expect(within(grid).getByRole("link", { name: /12:00 AM Last days, waits for its time, for Winter Barn/ })).toHaveAttribute("href", "/campaigns/a");
    fireEvent.click(screen.getByRole("button", { name: "The month after" }));
    expect(onMonth).toHaveBeenCalledWith("2027-01");
  });

  it("says so when the month is empty", async () => {
    show([(url) => (url.includes("/calendar/link") ? linkOff : url.includes("/v1/campaigns/calendar") ? calendarOf({ month: "2026-12", campaigns: [], emails: [] }) : undefined)]);
    expect(await screen.findByText("No campaign days or emails in December 2026.")).toBeInTheDocument();
  });

  it("makes a calendar link, shows it once, then turns it off after asking", async () => {
    const url = "https://mc.example/v1/calendar/abc.ics";
    let on = false;
    let posted = false;
    show([
      (u, init) => {
        if (!u.includes("/calendar/link")) return u.includes("/v1/campaigns/calendar") ? calendarOf() : undefined;
        if (init.method === "POST") {
          on = true;
          posted = true;
          return [200, { on: true, made_at: "2026-12-08T09:00:00Z", read_at: null, url }];
        }
        if (init.method === "DELETE") {
          on = false;
          return [200, { ok: true }];
        }
        return on ? [200, { on: true, made_at: "2026-12-08T09:00:00Z", read_at: null }] : linkOff;
      },
    ]);
    expect(await screen.findByText("You have no calendar link yet.")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Make my calendar link" }));
    expect(await screen.findByLabelText("Your calendar link")).toHaveValue(url);
    expect(screen.getByText(/only time it is shown/)).toBeInTheDocument();
    expect(posted).toBe(true);

    fireEvent.click(screen.getByRole("button", { name: "Turn off" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Turn off" }));
    expect(await screen.findByText("You have no calendar link yet.")).toBeInTheDocument();
    expect(screen.queryByLabelText("Your calendar link")).not.toBeInTheDocument();
  });

  it("asks before making a new link, which stops the old one", async () => {
    show([
      (u, init) =>
        u.includes("/calendar/link")
          ? init.method === "POST"
            ? [200, { on: true, made_at: "2026-12-08T10:00:00Z", read_at: null, url: "https://mc.example/v1/calendar/new.ics" }]
            : [200, { on: true, made_at: "2026-12-08T09:00:00Z", read_at: "2026-12-08T09:30:00Z" }]
          : u.includes("/v1/campaigns/calendar")
            ? calendarOf()
            : undefined,
    ]);
    expect(await screen.findByText(/A calendar last read it 8 Dec 2026, 3:00 PM/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Make a new link" }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("The old link stops at once.");
    fireEvent.click(within(dialog).getByRole("button", { name: "Make a new link" }));
    expect(await screen.findByLabelText("Your calendar link")).toHaveValue("https://mc.example/v1/calendar/new.ics");
  });
});

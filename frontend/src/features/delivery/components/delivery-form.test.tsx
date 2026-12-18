import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { arrivalOf, promiseOf, type Delivery } from "../api/delivery";
import { DeliveryForm } from "./delivery-form";

function page(version = 1): Delivery {
  return {
    version,
    ready_min_days: 2,
    ready_max_days: 4,
    road_days: 7,
    courier_min_days: 3,
    courier_max_days: 7,
    couriers: [
      { name: "Shiprocket", track_url: "https://shiprocket.co/tracking/{number}" },
      { name: "India Post", track_url: "" },
    ],
    created_by_name: "NORAVE",
    created_at: "2026-11-19T10:00:00Z",
    versions: [],
  };
}

function show(canManage: boolean) {
  const onSaved = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <DeliveryForm delivery={page()} canManage={canManage} onSaved={onSaved} />
    </QueryClientProvider>,
  );
  return { onSaved };
}

afterEach(() => vi.unstubAllGlobals());

describe("arrivalOf", () => {
  it("adds the courier days to the window in working days, as the store counts them", () => {
    // Friday 18 Dec 2026, 3:30 PM IST.
    expect(arrivalOf(new Date("2026-12-18T10:00:00Z"), [2, 4], [3, 7])).toEqual(["Thu 24 Dec", "Thu 31 Dec"]);
  });
  it("counts from the day in IST, not in UTC", () => {
    // Saturday 19 Dec 2026, 12:30 AM IST, still Friday in UTC: one working day later is Monday, Sunday skipped.
    expect(arrivalOf(new Date("2026-12-18T19:00:00Z"), [1, 1], [0, 0])).toEqual(["Mon 21 Dec", "Mon 21 Dec"]);
  });
});

describe("promiseOf", () => {
  it("reads like the store's promise", () => {
    expect(promiseOf(2, 4)).toBe("Leaves us in 2 to 4 working days");
    expect(promiseOf(3, 3)).toBe("Leaves us in 3 working days");
    expect(promiseOf(1, 1)).toBe("Leaves us in 1 working day");
  });
});

describe("DeliveryForm", () => {
  it("is read only and says why for someone without delivery.manage", () => {
    show(false);
    expect(screen.getByLabelText("From")).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save" })).not.toBeInTheDocument();
    expect(screen.getByText("Only owners and admins change delivery settings.")).toBeInTheDocument();
  });

  it("shows the shopper's words as the days change, and saves a new courier", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(u, init) => (u.endsWith("/v1/delivery") && init.method === "PUT" ? [200, page(2)] : undefined)]);
    const { onSaved } = show(true);
    expect(screen.getByText("Shoppers read: Leaves us in 2 to 4 working days")).toBeInTheDocument();
    await user.clear(screen.getByLabelText("To"));
    await user.type(screen.getByLabelText("To"), "5");
    expect(screen.getByText("Shoppers read: Leaves us in 2 to 5 working days")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Add courier" }));
    await user.type(screen.getAllByLabelText("Courier")[2], "Delhivery");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(onSaved).toHaveBeenCalledWith("Saved as version 2. Orders already paid keep the date they were given."));
    expect(JSON.parse(String(calls[0].init.body))).toMatchObject({ ready_min_days: 2, ready_max_days: 5, road_days: 7, courier_min_days: 3, courier_max_days: 7, couriers: [{ name: "Shiprocket" }, { name: "India Post" }, { name: "Delhivery", track_url: "" }] });
  });

  it("shows a courier's field error from the server", async () => {
    const user = userEvent.setup();
    stubApi([() => error(422, "VALIDATION", "Please check the highlighted fields.", { "couriers.1.track_url": "Put {number} once where the tracking number goes." })]);
    show(true);
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Put {number} once where the tracking number goes.")).toBeInTheDocument();
  });

  it("clears a row's message when it is edited, and every row message when a row is removed", async () => {
    const user = userEvent.setup();
    stubApi([() => error(422, "VALIDATION", "Please check the highlighted fields.", { "couriers.0.name": "Write the courier's name.", "couriers.1.track_url": "Put {number} once where the tracking number goes." })]);
    show(true);
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Write the courier's name.")).toBeInTheDocument();
    await user.type(screen.getAllByLabelText("Courier")[0], "x");
    expect(screen.queryByText("Write the courier's name.")).not.toBeInTheDocument();
    expect(screen.getByText("Put {number} once where the tracking number goes.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /^Remove Shiprocket/ }));
    expect(screen.queryByText("Put {number} once where the tracking number goes.")).not.toBeInTheDocument();
  });

  it("never removes the last courier", async () => {
    const user = userEvent.setup();
    show(true);
    await user.click(screen.getByRole("button", { name: "Remove India Post" }));
    expect(screen.getByRole("button", { name: "Remove Shiprocket" })).toBeDisabled();
  });

  it("previews the arrival dates from both windows, and sends the courier days", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([() => error(422, "VALIDATION", "Please check the highlighted fields.", { courier_max_days: "Use the same number as the first one or more." })]);
    show(true);
    expect(screen.getByText(/Bought today, shoppers read: Arrives between/)).toBeInTheDocument();
    await user.clear(screen.getByLabelText("Slowest"));
    expect(screen.getByText("Shoppers read: fix the days above")).toBeInTheDocument();
    await user.type(screen.getByLabelText("Slowest"), "2");
    expect(screen.getByText("Shoppers read: fix the days above")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Use the same number as the first one or more.")).toBeInTheDocument();
    expect(JSON.parse(String(calls[0].init.body))).toMatchObject({ courier_min_days: 3, courier_max_days: 2 });
  });

  it("sends the long on the road line and shows its message", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([() => error(422, "VALIDATION", "Please check the highlighted fields.", { road_days: "Use 3 to 30 days." })]);
    show(true);
    // A cleared box is sent as 0, which the server refuses: it never quietly falls back to 7.
    await user.clear(screen.getByLabelText("After"));
    await user.click(screen.getByRole("button", { name: /save/i }));
    expect(await screen.findByText("Use 3 to 30 days.")).toBeInTheDocument();
    expect(JSON.parse(String(calls[0].init.body))).toMatchObject({ road_days: 0 });
  });
});

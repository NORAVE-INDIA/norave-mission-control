import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { alertsLine, OrderAlertsSwitch } from "./order-alerts-switch";

afterEach(() => vi.unstubAllGlobals());

describe("alertsLine", () => {
  it("says the amount comes only for money roles", () => {
    expect(alertsLine({ on: true, default: true, money: true })).toContain("with what was paid");
    expect(alertsLine({ on: true, default: true, money: false })).toContain("only owners, admins and finance see money");
  });
  it("says how to switch on when off", () => {
    expect(alertsLine({ on: false, default: false, money: false })).toMatch(/^Off\./);
  });
  it("never uses an em dash", () => {
    for (const on of [true, false]) for (const money of [true, false]) expect(alertsLine({ on, default: on, money })).not.toMatch(/—|--/);
  });
});

describe("OrderAlertsSwitch", () => {
  it("offers Try again when the alerts did not load, and shows the switch once they do", async () => {
    let down = true;
    stubApi([
      (url) =>
        url.endsWith("/v1/account/order-alerts")
          ? down
            ? [503, { error: { code: "DOWN", message: "Mission Control could not be reached." } }]
            : [200, { on: true, default: true, money: true }]
          : undefined,
    ]);
    render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}><OrderAlertsSwitch /></QueryClientProvider>);
    expect(await screen.findByText("Your order alerts did not load")).toBeInTheDocument();
    down = false;
    await userEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByRole("switch", { name: "Email me when an order is paid" })).toBeChecked();
  });
});

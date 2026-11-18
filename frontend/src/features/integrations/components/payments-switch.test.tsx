import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Payments } from "../api/schemas";
import type { SwitchRights } from "../lib/payments";
import { PaymentsSwitch } from "./payments-switch";

function json(status: number, body: unknown) {
  return Promise.resolve(new Response(JSON.stringify(body), { status }));
}

function show(start: Payments, rights: SwitchRights) {
  const calls: string[] = [];
  let now = start;
  vi.stubGlobal(
    "fetch",
    vi.fn((_url: string, init?: RequestInit) => {
      if (init?.method === "PUT") {
        const engine = (JSON.parse(String(init.body)) as { engine: string }).engine;
        calls.push(engine);
        now = { ...now, engine: engine as Payments["engine"] };
        return json(200, now);
      }
      return json(200, now);
    }),
  );
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <PaymentsSwitch rights={rights} />
    </QueryClientProvider>,
  );
  return calls;
}

const owner = { canSwitch: true, canLive: true };
const admin = { canSwitch: true, canLive: false };

afterEach(() => vi.unstubAllGlobals());

describe("PaymentsSwitch", () => {
  it("shows the position, with closed choices and why", async () => {
    show({ engine: "simulator", key_mode: "", secret_saved: false }, owner);
    expect(await screen.findByRole("radio", { name: /Test checkout/ })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByRole("radio", { name: /Razorpay test/ })).toBeDisabled();
    expect(screen.getByRole("radio", { name: /Real payments/ })).toBeDisabled();
    expect(screen.getByText("Save the Razorpay key ID and key secret above to use Razorpay.")).toBeInTheDocument();
    expect(screen.getByText(/Test payment mark/)).toBeInTheDocument();
  });

  it("switches to Razorpay test straight away", async () => {
    const calls = show({ engine: "simulator", key_mode: "test", secret_saved: true }, admin);
    await userEvent.click(await screen.findByRole("radio", { name: /Razorpay test/ }));
    await waitFor(() => expect(calls).toEqual(["razorpay_test"]));
    await waitFor(() => expect(screen.getByRole("radio", { name: /Razorpay test/ })).toHaveAttribute("aria-checked", "true"));
    expect(screen.getByText("Only the owner turns on real payments.")).toBeInTheDocument();
  });

  it("asks once more before real payments, and nothing moves when the owner cancels", async () => {
    const calls = show({ engine: "simulator", key_mode: "live", secret_saved: true }, owner);
    await userEvent.click(await screen.findByRole("radio", { name: /Real payments/ }));
    expect(screen.getByRole("dialog", { name: "Turn on real payments?" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(calls).toEqual([]);
    await userEvent.click(screen.getByRole("radio", { name: /Real payments/ }));
    await userEvent.click(screen.getByRole("button", { name: "Turn on real payments" }));
    await waitFor(() => expect(calls).toEqual(["razorpay_live"]));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(screen.getByText("Shoppers pay for real. A change reaches the store within a minute.")).toBeInTheDocument();
  });

  it("an admin sees real payments locked on, with the reason", async () => {
    show({ engine: "razorpay_live", key_mode: "live", secret_saved: true }, admin);
    expect(await screen.findByText("Real payments are on. Only the owner turns them off.")).toBeInTheDocument();
    for (const name of [/Test checkout/, /Razorpay test/, /Real payments/]) expect(screen.getByRole("radio", { name })).toBeDisabled();
  });
});

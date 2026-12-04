import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import type { DiscountCode } from "../api/discounts";
import { DiscountSheet } from "./discount-sheet";

afterEach(() => vi.unstubAllGlobals());

const saved: DiscountCode = {
  id: "d1", code: "WELCOME10", kind: "percent", value: 10, applies_to: "all", target_count: 0, targets: [], min_order_rupees: 0,
  max_uses: null, max_per_person: 1, starts_at: null, ends_at: null, first_order_only: false, active: true, creator: "",
  note: "", version: 1, updated_by_name: "QA Owner", updated_at: "2026-12-05T00:00:00Z", uses: 0,
};

function show(ui: React.ReactNode, answer: (body: Record<string, unknown>) => [number, unknown] = () => [201, saved]) {
  const api = stubApi([(url, init) => (url.includes("/v1/discounts") && init.method && init.method !== "GET" ? answer(JSON.parse(String(init.body))) : undefined)]);
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>{ui}</QueryClientProvider>);
  return api;
}

describe("a redeem code", () => {
  it("makes a code in upper case with the live example in whole rupees", async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    const { calls } = show(<DiscountSheet code={null} open editable onOpenChange={onOpenChange} />);
    await user.type(screen.getByLabelText("Code"), "welcome10");
    await user.clear(screen.getByLabelText("Percent off"));
    await user.type(screen.getByLabelText("Percent off"), "15");
    expect(screen.getByText("A ₹2,499 piece becomes ₹2,125.")).toBeInTheDocument();
    await user.dblClick(screen.getByRole("button", { name: "Make code" }));
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(calls.filter((c) => c.init.method === "POST")).toHaveLength(1);
    const body = JSON.parse(String(calls.find((c) => c.init.method === "POST")?.init.body));
    expect(body).toMatchObject({ code: "WELCOME10", kind: "percent", value: 15, applies_to: "all", targets: [], version: 0 });
  });

  it("shows the server's refusal on its field and stays open", async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    show(<DiscountSheet code={saved} open editable onOpenChange={onOpenChange} />, () => [
      400,
      { error: { code: "VALIDATION", message: "Please check the highlighted fields.", fields: { code: "Another code is already WELCOME10." } } },
    ]);
    await user.click(screen.getByRole("button", { name: "Save code" }));
    expect(await screen.findByText("Another code is already WELCOME10.")).toBeInTheDocument();
    expect(screen.getByLabelText("Code")).toHaveAttribute("aria-invalid", "true");
    expect(onOpenChange).not.toHaveBeenCalled();
  });

  it("is read only, saying why, for a role that does not change prices", () => {
    show(<DiscountSheet code={saved} open editable={false} onOpenChange={() => {}} />);
    expect(screen.getByText("Only owners and admins change prices and codes.")).toBeInTheDocument();
    expect(screen.getByLabelText("Code")).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save code" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Switch off" })).toBeNull();
  });
});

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
  note: "", version: 1, updated_by_name: "QA Owner", updated_at: "2026-12-05T00:00:00Z", uses: 0, batch_size: null, codes_used: 0,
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

  it("makes a batch of one-off codes: how many, how they start, one use each", async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    const { calls } = show(<DiscountSheet code={null} open editable onOpenChange={onOpenChange} />);
    await user.click(screen.getByRole("radio", { name: "A batch of codes" }));
    expect(screen.getByLabelText("Uses for each code")).toHaveValue("1");
    await user.type(screen.getByLabelText("Codes start with"), "diwali");
    expect(screen.getByText("Each code is this, a dash and 8 letters and numbers, like DIWALI-7KQ3MZP2.")).toBeInTheDocument();
    await user.clear(screen.getByLabelText("How many codes"));
    await user.type(screen.getByLabelText("How many codes"), "200");
    await user.click(screen.getByRole("button", { name: "Make code" }));
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    const body = JSON.parse(String(calls.find((c) => c.init.method === "POST")?.init.body));
    expect(body).toMatchObject({ code: "DIWALI", batch_size: 200, max_uses: 1 });
  });

  it("keeps a made batch's start, says how many codes were used, and offers the download", () => {
    show(<DiscountSheet code={{ ...saved, code: "DIWALI", batch_size: 200, codes_used: 37, uses: 37, max_uses: 1 }} open editable onOpenChange={() => {}} />);
    expect(screen.getByLabelText("Codes start with")).toHaveAttribute("readonly");
    expect(screen.getByText("A batch keeps the start its codes were made with.")).toBeInTheDocument();
    expect(screen.getByText("37 of 200 codes used")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Download the codes" })).toBeInTheDocument();
    expect(screen.queryByRole("radio", { name: "A batch of codes" })).toBeNull();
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

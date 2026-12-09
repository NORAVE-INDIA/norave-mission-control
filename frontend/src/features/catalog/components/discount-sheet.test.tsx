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

/** Goes on to the next question and waits for it to be drawn. */
async function next(user: ReturnType<typeof userEvent.setup>, heading: string) {
  await user.click(screen.getByRole("button", { name: "Next" }));
  return screen.findByRole("heading", { name: heading });
}

describe("a new redeem code, one question at a time", () => {
  it("makes a code in upper case from quick picks, with the live example in whole rupees", async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    const { calls } = show(<DiscountSheet code={null} open editable onOpenChange={onOpenChange} />);
    expect(screen.getByRole("radio", { name: /Percent off/ })).toHaveAttribute("aria-checked", "true");
    await next(user, "How much off?");
    // Your own percent stops at 100, the most the server takes.
    await user.type(screen.getByLabelText("How much off?, your own"), "1000");
    expect(screen.getByLabelText("How much off?, your own")).toHaveValue("100");
    await user.clear(screen.getByLabelText("How much off?, your own"));
    await user.click(screen.getByRole("radio", { name: /15% off/ }));
    await next(user, "One code, or a batch?");
    await next(user, "What will shoppers type?");
    expect(screen.getByRole("button", { name: "Next" })).toBeDisabled();
    expect(screen.getByText("Type the code.")).toBeInTheDocument();
    // A space never lands in a code.
    await user.type(screen.getByLabelText("What will shoppers type?"), "welcome 10");
    expect(screen.getByLabelText("What will shoppers type?")).toHaveValue("WELCOME10");
    await next(user, "Which pieces does it work on?");
    await next(user, "Anything else?");
    await next(user, "Ready to make it?");
    expect(screen.getByText("A ₹2,499 piece becomes ₹2,125.")).toBeInTheDocument();
    expect(screen.getByText("WELCOME10")).toBeInTheDocument();
    await user.dblClick(screen.getByRole("button", { name: "Make code" }));
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(calls.filter((c) => c.init.method === "POST")).toHaveLength(1);
    const body = JSON.parse(String(calls.find((c) => c.init.method === "POST")?.init.body));
    expect(body).toMatchObject({ code: "WELCOME10", kind: "percent", value: 15, applies_to: "all", targets: [], version: 0, max_per_person: 1, first_order_only: false });
  });

  it("makes a batch of one-off codes from a typed count, with no limit in all to ask", async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    const { calls } = show(<DiscountSheet code={null} open editable onOpenChange={onOpenChange} />);
    await next(user, "How much off?");
    await next(user, "One code, or a batch?");
    await user.click(screen.getByRole("radio", { name: /A batch of codes/ }));
    expect(screen.getByRole("radio", { name: "50 codes" })).toHaveAttribute("aria-checked", "true");
    await user.type(screen.getByLabelText("How many codes, your own"), "200");
    expect(screen.getByRole("radio", { name: "50 codes" })).toHaveAttribute("aria-checked", "false");
    await next(user, "How should the codes start?");
    await user.type(screen.getByLabelText("How should the codes start?"), "diwali");
    expect(screen.getByText("Each code is this, a dash and 8 letters and numbers, like DIWALI-7KQ3MZP2.")).toBeInTheDocument();
    await next(user, "Which pieces does it work on?");
    await next(user, "Anything else?");
    expect(screen.queryByRole("button", { name: /A limit on uses in all/ })).toBeNull();
    await next(user, "Ready to make it?");
    await user.click(screen.getByRole("button", { name: "Make codes" }));
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    const body = JSON.parse(String(calls.find((c) => c.init.method === "POST")?.init.body));
    expect(body).toMatchObject({ code: "DIWALI", batch_size: 200, max_uses: 1 });
  });

  it("opens an extra's choices under it, saves a pick with its value in the line, and shows a refusal on its line", async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    show(<DiscountSheet code={null} open editable onOpenChange={onOpenChange} />, () => [
      400,
      { error: { code: "VALIDATION", message: "Please check the highlighted fields.", fields: { code: "Another code is already WELCOME10." } } },
    ]);
    for (const h of ["How much off?", "One code, or a batch?", "What will shoppers type?"]) await next(user, h);
    await user.type(screen.getByLabelText("What will shoppers type?"), "welcome10");
    for (const h of ["Which pieces does it work on?", "Anything else?"]) await next(user, h);
    const bag = screen.getByRole("button", { name: /Needs a smallest bag/ });
    expect(bag).toHaveAttribute("aria-expanded", "false");
    await user.click(bag);
    expect(bag).toHaveAttribute("aria-expanded", "true");
    // A quick pick saves, closes the choices, gives the focus back to the row and says the value in its line.
    await user.click(screen.getByRole("radio", { name: "₹2,500 or more" }));
    await waitFor(() => expect(screen.queryByRole("radio", { name: "₹2,500 or more" })).toBeNull());
    expect(bag).toHaveAttribute("aria-expanded", "false");
    expect(bag).toHaveFocus();
    expect(screen.getByText("Works only when the bag comes to ₹2,500 or more.")).toBeInTheDocument();
    // A typed number saves with Enter, and never sends the question on.
    await user.click(screen.getByRole("button", { name: /More than one use for each person/ }));
    await user.type(screen.getByLabelText("How many times for each person?, your own"), "4{Enter}");
    expect(await screen.findByText("Each person may use it up to 4 times.")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Anything else?" })).toBeInTheDocument();
    await user.click(screen.getByRole("checkbox", { name: /First order only/ }));
    await next(user, "Ready to make it?");
    expect(screen.getByText("₹2,500 or more")).toBeInTheDocument();
    expect(screen.getByText("Up to 4 times")).toBeInTheDocument();
    expect(screen.getByText("First orders only")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Change smallest bag" }));
    expect(await screen.findByRole("heading", { name: "Anything else?" })).toBeInTheDocument();
    await next(user, "Ready to make it?");
    await user.click(screen.getByRole("button", { name: "Make code" }));
    expect(await screen.findByText("Another code is already WELCOME10.")).toBeInTheDocument();
    expect(onOpenChange).not.toHaveBeenCalled();
  });

  it("puts back an extra taken off, so it is never saved", async () => {
    const user = userEvent.setup();
    const { calls } = show(<DiscountSheet code={null} open editable onOpenChange={() => {}} />);
    for (const h of ["How much off?", "One code, or a batch?", "What will shoppers type?"]) await next(user, h);
    await user.type(screen.getByLabelText("What will shoppers type?"), "welcome10");
    for (const h of ["Which pieces does it work on?", "Anything else?"]) await next(user, h);
    await user.click(screen.getByRole("checkbox", { name: /First order only/ }));
    await user.click(screen.getByRole("checkbox", { name: /First order only/ }));
    // A set extra opens again with Not needed, which takes it off.
    await user.click(screen.getByRole("button", { name: /Needs a smallest bag/ }));
    await user.click(screen.getByRole("radio", { name: "₹1,500 or more" }));
    await user.click(screen.getByRole("button", { name: /Needs a smallest bag/ }));
    await user.click(screen.getByRole("button", { name: "Not needed" }));
    expect(await screen.findByText("Works only when the bag comes to a set amount or more.")).toBeInTheDocument();
    await next(user, "Ready to make it?");
    await user.click(screen.getByRole("button", { name: "Make code" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "POST")).toBe(true));
    const body = JSON.parse(String(calls.find((c) => c.init.method === "POST")?.init.body));
    expect(body).toMatchObject({ first_order_only: false, min_order_rupees: 0 });
  });
});

describe("a made redeem code", () => {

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

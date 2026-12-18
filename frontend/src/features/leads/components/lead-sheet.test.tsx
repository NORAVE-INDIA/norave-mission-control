import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi } from "@/test/api-mock";

import { leadSchema } from "../api/schemas";
import { LeadSheet } from "./lead-sheet";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }) }));
afterEach(() => vi.unstubAllGlobals());

const lead = leadSchema.parse({ id: "l1", kind: "supplier", name: "Agra Leather Works", category: "Leather goods", phone: "98765 43210", notes: "Ask for Ravi.", source: "places", status: "new", created_at: "2026-12-01T10:00:00Z", updated_at: "2026-12-01T10:00:00Z" });

function show(canManage: boolean) {
  const onClose = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <LeadSheet lead={lead} canManage={canManage} onClose={onClose} />
    </QueryClientProvider>,
  );
  return onClose;
}

describe("LeadSheet", () => {
  it("moves a lead on with one tap on where it stands, and saves it", async () => {
    granted = ["leads.manage"];
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/leads/l1") && init.method === "PUT" ? [200, { ...lead, status: "contacted" }] : undefined)]);
    const onClose = show(true);
    await userEvent.click(screen.getByRole("radio", { name: "Contacted" }));
    expect(screen.getByRole("radio", { name: "Contacted" })).toHaveAttribute("aria-checked", "true");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(onClose).toHaveBeenCalledWith("Lead saved."));
    expect(JSON.parse(String(calls.find((c) => c.init.method === "PUT")!.init.body))).toMatchObject({ status: "contacted", kind: "supplier" });
  });

  it("writes a first message from the lead, unsaved, and opens WhatsApp with it typed in", async () => {
    granted = ["leads.manage"];
    const { calls } = stubApi([(url) => (url.includes("/v1/ai/text") ? [200, { text: "Hello Ravi, NORAVÉ makes western wear.", problems: [] }] : undefined)]);
    show(true);
    await userEvent.click(screen.getByRole("button", { name: "Write First message for me with AI" }));
    expect(await screen.findByDisplayValue("Hello Ravi, NORAVÉ makes western wear.")).toBeInTheDocument();
    expect(screen.getByText(/Read it, then send\./)).toBeInTheDocument();
    const sent = JSON.parse(String(calls.find((c) => c.url.includes("/v1/ai/text"))!.init.body));
    expect(sent).toMatchObject({ field: "lead.message", action: "fill" });
    expect(sent.text).toContain("Business: Agra Leather Works");
    expect(screen.getByRole("link", { name: "Send on WhatsApp" })).toHaveAttribute("href", "https://wa.me/919876543210?text=Hello%20Ravi%2C%20NORAV%C3%89%20makes%20western%20wear.");
    expect(calls.some((c) => c.init.method === "PUT")).toBe(false);
  });

  it("tells someone who only reads leads why nothing can be changed, and offers no message", () => {
    granted = ["leads.view"];
    stubApi([]);
    show(false);
    expect(screen.getByText(/Owners, admins and operations change leads/)).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "New" })).toBeDisabled();
    expect(screen.queryByLabelText("First message")).not.toBeInTheDocument();
  });
});

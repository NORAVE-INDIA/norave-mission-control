import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { BalancesView } from "./balances-view";

const standing = (over: Record<string, unknown> = {}) => ({
  balances: [
    { partner_id: "p-k", name: "Akash", active: true, me: true, paid_paise: 0, share_paise: 98333, sent_paise: 0, received_paise: 0, net_paise: -98333 },
    { partner_id: "p-s", name: "Simran", active: true, me: false, paid_paise: 295000, share_paise: 98334, sent_paise: 0, received_paise: 0, net_paise: 196666 },
    { partner_id: "p-h", name: "Harman", active: true, me: false, paid_paise: 0, share_paise: 98333, sent_paise: 0, received_paise: 0, net_paise: -98333 },
  ],
  payments: [
    { from_id: "p-k", from_name: "Akash", to_id: "p-s", to_name: "Simran", amount_paise: 98333 },
    { from_id: "p-h", from_name: "Harman", to_id: "p-s", to_name: "Simran", amount_paise: 98333 },
  ],
  settlements: [
    {
      id: "s1", status: "deleted", from_id: "p-h", from_name: "Harman", to_id: "p-s", to_name: "Simran", amount_paise: 50000, paid_on: "2026-12-04",
      payment_mode: "upi", note: "", created_by_name: "Harman", created_at: "2026-12-04T10:00:00Z", deleted_by_name: "Simran", delete_reason: "Bounced", can_delete: false,
    },
  ],
  record_any: false,
  ...over,
});

function show(mayRecord = true) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <BalancesView mayRecord={mayRecord} />
    </QueryClientProvider>,
  );
}

afterEach(() => vi.unstubAllGlobals());

// Phase 9d: where everyone stands in words, the person's own first; who pays whom, recordable only where allowed;
// payments made, a deleted one with its reason.
describe("BalancesView", () => {
  it("says where each partner stands and lets a partner record only their own payment", async () => {
    stubApi([() => [200, standing()]]);
    show();
    expect(await screen.findByText("You owe ₹983.33")).toBeInTheDocument();
    expect(screen.getByText("Is owed ₹1,966.66")).toBeInTheDocument();
    const pays = within(screen.getByRole("list", { name: "Payments that even everyone out" })).getAllByRole("listitem");
    expect(within(pays[0]).getByRole("button", { name: "Record this payment" })).toBeInTheDocument();
    expect(within(pays[1]).queryByRole("button")).toBeNull();
    expect(screen.getByText("You record payments you made or received. The owner, admin or finance record the others.")).toBeInTheDocument();
    expect(screen.getByText("Deleted by Simran: Bounced")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Delete the payment/ })).toBeNull();
  });

  it("fills the payment in from a suggested one and records it", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([
      (url, init) =>
        url.endsWith("/v1/settlements") && init.method === "POST"
          ? // The server answers after a moment, as a real one does, so the second tap lands while the first is on its way.
            new Promise((done) =>
              setTimeout(() => done([201, { ...standing().settlements[0], id: "s2", status: "recorded", from_id: "p-k", to_id: "p-s", amount_paise: 98333, can_delete: true }]), 30),
            )
          : undefined,
      () => [200, standing()],
    ]);
    show();
    await user.click(await screen.findByRole("button", { name: "Record this payment" }));
    // A double tap records one payment.
    await user.dblClick(screen.getByRole("button", { name: "Record payment" }));
    expect(calls.filter((c) => c.init.method === "POST")).toHaveLength(1);
    const post = calls.find((c) => c.init.method === "POST");
    expect(JSON.parse(String(post?.init.body))).toMatchObject({ from_id: "p-k", to_id: "p-s", amount_paise: 98333, payment_mode: "upi" });
  });

  it("says everyone is square, and a role that may not record gets no buttons", async () => {
    stubApi([() => [200, standing({ payments: [], settlements: [] })]]);
    show(false);
    expect(await screen.findByText("Everyone is square.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Record a payment" })).toBeNull();
  });
});

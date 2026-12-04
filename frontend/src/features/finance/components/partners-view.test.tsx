import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { PartnersView } from "./partners-view";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({
  useSession: () => ({ can: (p: string) => granted.includes(p) }),
}));

const partner = (staff: string, name: string, bp: number, role = "owner") => ({
  id: `p-${staff}`, staff_id: staff, name, share_bp: bp, active: true, joined_at: "2026-12-05T00:00:00Z", left_at: null, role, status: "active",
});
const set = (over: Record<string, unknown> = {}) => ({
  revision: 4,
  equal: true,
  partners: [partner("s1", "Simran", 5000), partner("s2", "Akash", 5000, "editor")],
  past: [{ ...partner("s3", "Harman", 0, "admin"), active: false, left_at: "2026-12-01T00:00:00Z" }],
  people: [
    { id: "s1", name: "Simran", role: "owner", status: "active" },
    { id: "s2", name: "Akash", role: "editor", status: "active" },
    { id: "s3", name: "Harman", role: "admin", status: "active" },
  ],
  ...over,
});

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <PartnersView />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  granted = ["expenses.view"];
});
afterEach(() => vi.unstubAllGlobals());

// Phase 9a: the owner chooses the partners and their shares; everyone else who may see expenses reads them.
describe("Partners", () => {
  it("is read only, saying why, for anyone but the owner", async () => {
    stubApi([() => [200, set({ people: undefined })]]);
    show();
    expect(await screen.findByText("Akash")).toBeInTheDocument();
    expect(screen.getByText("Only the owner chooses the partners and their shares.")).toBeInTheDocument();
    expect(screen.getAllByText("50%")).toHaveLength(2);
    expect(screen.queryByRole("button", { name: "Save partners" })).toBeNull();
    expect(screen.getByText("Harman, until 1 Dec 2026")).toBeInTheDocument();
  });

  it("lets the owner add a partner with equal shares, and save the whole set", async () => {
    granted = ["expenses.view", "partners.manage"];
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/partners") && init.method === "PUT" ? [200, set({ revision: 5 })] : [200, set()])]);
    show();
    await screen.findByText("Akash");
    await user.click(screen.getByRole("combobox", { name: "Add a partner" }));
    await user.click(await screen.findByRole("option", { name: /Harman/ }));
    // Three equal partners: the first takes the odd basis point, as the server works it out.
    expect(screen.getByText("33.34%")).toBeInTheDocument();
    expect(screen.getAllByText("33.33%")).toHaveLength(2);
    await user.dblClick(screen.getByRole("button", { name: "Save partners" }));
    const puts = calls.filter((c) => c.init.method === "PUT");
    expect(puts).toHaveLength(1);
    expect(JSON.parse(String(puts[0].init.body))).toEqual({
      revision: 4,
      equal: true,
      partners: [{ staff_id: "s1", share_bp: 0 }, { staff_id: "s2", share_bp: 0 }, { staff_id: "s3", share_bp: 0 }],
    });
  });

  it("holds set shares to 100% before it saves", async () => {
    granted = ["expenses.view", "partners.manage"];
    const user = userEvent.setup();
    stubApi([() => [200, set()]]);
    show();
    await screen.findByText("Akash");
    await user.click(screen.getByRole("radio", { name: "Set shares" }));
    const akash = screen.getByLabelText("Akash's share in percent");
    await user.clear(akash);
    await user.type(akash, "40");
    expect(screen.getByText("Adds to 90%, 10% to go.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save partners" })).toBeDisabled();
    // A blank or unreadable share never lets Save on, even when the rest add up.
    await user.clear(akash);
    expect(screen.getByText("Give each partner a share, like 50 or 33.5.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save partners" })).toBeDisabled();
    await user.type(akash, "50abc");
    expect(screen.getByRole("button", { name: "Save partners" })).toBeDisabled();
    await user.clear(akash);
    await user.type(akash, "50");
    expect(screen.getByText("Adds to 100%.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save partners" })).toBeEnabled();
  });
});

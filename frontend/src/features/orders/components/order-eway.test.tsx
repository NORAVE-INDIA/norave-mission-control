import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";

import type { OrderDetail } from "../api/schemas";
import { EwayPart } from "./order-eway";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
const mutate = vi.fn();
vi.mock("@/features/finance/api/eway", () => ({ useSetOrderEway: () => ({ mutate, isPending: false, error: null, reset: vi.fn() }) }));
beforeEach(() => {
  granted = ["orders.view", "orders.fulfil"];
  mutate.mockReset();
});

const order = (eway: OrderDetail["eway"]) => ({ id: "o1", eway }) as unknown as OrderDetail;

describe("EwayPart", () => {
  it("lets whoever packs keep a 12 digit number, and only that", async () => {
    render(<EwayPart order={order(null)} />);
    expect(screen.getByText("Needs an e-way bill before it ships")).toBeInTheDocument();
    const keep = screen.getByRole("button", { name: /Keep number/ });
    await userEvent.type(screen.getByLabelText("E-way bill number"), "12345");
    expect(keep).toBeDisabled();
    await userEvent.type(screen.getByLabelText("E-way bill number"), "1234567");
    await userEvent.click(keep);
    expect(mutate).toHaveBeenCalledWith("123451234567", expect.anything());
  });

  it("shows the kept number with who typed it, and a way to change it", () => {
    render(<EwayPart order={order({ number: "331009876543", entered_by_name: "Test Packer", entered_at: "2026-12-07T06:30:00Z" })} />);
    expect(screen.getByText("331009876543")).toBeInTheDocument();
    expect(screen.getByText(/by Test Packer/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Change/ })).toBeInTheDocument();
  });

  it("tells a role that does not pack who types it, with no box", () => {
    granted = ["orders.view", "invoices.view"];
    render(<EwayPart order={order(null)} />);
    expect(screen.queryByLabelText("E-way bill number")).not.toBeInTheDocument();
    expect(screen.getByText(/Whoever packs orders types it here/)).toBeInTheDocument();
  });
});

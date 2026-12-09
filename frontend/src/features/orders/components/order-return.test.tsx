import { fireEvent, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";

import type { OrderDetail } from "../api/schemas";
import { ReturnPart, pieceText, returnStateText } from "./order-return";

let granted: string[] = [];
const mutate = vi.fn();
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("@/features/news/components/news-bits", () => ({ NewsPart: ({ children }: { children: ReactNode }) => children }));
vi.mock("../api/hooks", () => ({
  useAnswerReturn: () => ({ mutate, isPending: false }),
  useReturnPickup: () => ({ mutate, isPending: false }),
  useSettleReturn: () => ({ mutate, isPending: false }),
}));

type Request = OrderDetail["returns"][number];
const request = (over: Partial<Request> = {}): Request => ({
  number: "R-1001",
  state: "asked",
  exchange: false,
  refuse_reason: "",
  asked_at: "2026-12-09T09:30:00Z",
  closed_at: null,
  decided_at: null,
  decided_by: "",
  photos: 2,
  pickup: null,
  pieces: [{ line: "l1", name: "Ranch Belt", size: "M", colour: "Brown", quantity: 1, reason: "damaged", new_size: "", left: 1, checks: [], outcome: "", refund_paise: 0 }],
  settled_by: "",
  send_back_reason: "",
  exchange_order_id: "",
  exchange_number: "",
  refund: "",
  refund_paise: 0,
  ...over,
});
const order = (returns: Request[]) => ({ id: "o1", number: "NRV-1001", status: "delivered", returns }) as unknown as OrderDetail;

describe("returns and exchanges on an order", () => {
  it("says each piece and why in a line", () => {
    expect(pieceText({ name: "Ranch Belt", size: "M", colour: "Brown", quantity: 1, reason: "damaged", new_size: "" })).toBe("Ranch Belt, M, Brown, 1 piece: damaged");
    expect(pieceText({ name: "Chelsea Boot", size: "8", colour: "", quantity: 2, reason: "size", new_size: "9" })).toBe("Chelsea Boot, 8, 2 pieces: wants size 9");
    expect(pieceText({ name: "Wallet", size: "", colour: "", quantity: 1, reason: "wrong", new_size: "" })).toBe("Wallet, 1 piece: the wrong piece");
  });

  it("says where a request stands, with who answered and the shopper's reason when refused", () => {
    expect(returnStateText(request({ exchange: true }))).toContain("new size is held");
    expect(returnStateText(request({ state: "refused", decided_by: "Simran", decided_at: "2026-12-09T10:00:00Z", refuse_reason: "The piece was worn." }))).toMatch(/^Not accepted by Simran .*: The piece was worn\.$/);
    expect(returnStateText(request({ state: "called_off" }))).toBe("Called off by the shopper.");
    expect(returnStateText(request({ state: "arrived" }))).toBe("Back with us. Check each piece in: fine ones go back in stock.");
    const done = { ...request().pieces[0], left: 0 };
    expect(returnStateText(request({ state: "arrived", pieces: [done] }))).toBe("Back with us. Every piece is checked in.");
  });

  it("shows nothing on an order with no request", () => {
    granted = ["orders.fulfil", "orders.view_contact"];
    const { container } = render(<ReturnPart order={order([])} onDone={() => {}} />);
    expect(container).toBeEmptyDOMElement();
  });

  it("lets the people who pack and send approve or refuse, with the shopper's photos", () => {
    granted = ["orders.fulfil", "orders.view_contact"];
    render(<ReturnPart order={order([request()])} onDone={() => {}} />);
    expect(screen.getByText("The shopper asked to return")).toBeInTheDocument();
    expect(screen.getByText("Ranch Belt, M, Brown, 1 piece: damaged")).toBeInTheDocument();
    expect(screen.getAllByRole("img")).toHaveLength(2);
    expect(screen.getByRole("img", { name: "Photo 1 of 2 from the shopper" })).toHaveAttribute("src", expect.stringContaining("/v1/orders/o1/returns/R-1001/photos/1"));
    fireEvent.click(screen.getByRole("button", { name: "Approve" }));
    expect(mutate).toHaveBeenCalledWith({ id: "o1", number: "R-1001", body: { action: "approve" } }, expect.anything());
    expect(screen.getByRole("button", { name: "Refuse" })).toBeInTheDocument();
  });

  it("tells everyone else who answers, and hides the photos from people who may not see the address", () => {
    granted = [];
    render(<ReturnPart order={order([request({ exchange: true })])} onDone={() => {}} />);
    expect(screen.getByText("The shopper asked to exchange")).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByRole("img")).toBeNull();
    expect(screen.getByText("2 photos from the shopper. Only people who see the address see them.")).toBeInTheDocument();
    expect(screen.getByText("Only owners, admins and operations answer a return or exchange.")).toBeInTheDocument();
  });

  it("keeps an approved request refusable, and settled ones as a short history", () => {
    granted = ["orders.fulfil"];
    render(
      <ReturnPart
        order={order([
          request({ number: "R-1002", state: "approved", decided_by: "Harman" }),
          request({ state: "refused", closed_at: "2026-12-08T10:00:00Z", refuse_reason: "Worn." }),
          request({ number: "R-1003", state: "settled", closed_at: "2026-12-09T10:00:00Z", pieces: [{ ...request().pieces[0], left: 0, outcome: "send_back" }] }),
        ])}
        onDone={() => {}}
      />,
    );
    expect(screen.getByText("Ranch Belt, M, Brown, 1 piece: damaged. Sent back to the shopper.")).toBeInTheDocument();
    expect(screen.getByText("Returns and exchanges")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Approve" })).toBeNull();
    expect(screen.getByRole("button", { name: "Refuse" })).toBeInTheDocument();
    expect(screen.getByRole("list", { name: "Earlier returns and exchanges" })).toHaveTextContent("Not accepted");
  });
});

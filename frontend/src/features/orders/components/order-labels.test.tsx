import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { ApiError } from "@/lib/api/client";

import type { OrderDetail } from "../api/schemas";
import { LabelsPart } from "./order-labels";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
const mutate = vi.fn();
let state: { isPending: boolean; isError: boolean; error: unknown; variables?: string } = { isPending: false, isError: false, error: null };
vi.mock("../api/hooks", () => ({ usePieceLabels: () => ({ mutate, ...state }) }));

beforeEach(() => {
  granted = ["orders.view", "orders.fulfil"];
  state = { isPending: false, isError: false, error: null };
  mutate.mockClear();
});

const order = (over: Partial<OrderDetail>) => ({ id: "o1", status: "packed", is_test: false, ...over }) as unknown as OrderDetail;

describe("LabelsPart", () => {
  it("is not shown before payment or after a cancel", () => {
    for (const status of ["pending", "cancelled", "refunded"]) {
      const { container, unmount } = render(<LabelsPart order={order({ status })} />);
      expect(container).toBeEmptyDOMElement();
      unmount();
    }
  });

  it("prints on A4 or a label printer for the people who pack", () => {
    render(<LabelsPart order={order({})} />);
    fireEvent.click(screen.getByRole("button", { name: "Print on A4" }));
    fireEvent.click(screen.getByRole("button", { name: "Label printer" }));
    expect(mutate.mock.calls.map((c) => c[0])).toEqual(["a4", "4x6"]);
  });

  it("tells other roles why they cannot print", () => {
    granted = ["orders.view"];
    render(<LabelsPart order={order({})} />);
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.getByText(/Only owners, admins and operations print piece labels/)).toBeInTheDocument();
  });

  it("shows the server's refusal in plain words", () => {
    state = { isPending: false, isError: true, error: new ApiError(422, "LABEL_DETAILS_MISSING", "Fill in the product's legal details first, in Products: Chelsea Boot needs consumer care details.") };
    render(<LabelsPart order={order({})} />);
    expect(screen.getByRole("alert")).toHaveTextContent("Chelsea Boot needs consumer care details");
  });

  it("says which sheet it is preparing and holds both buttons meanwhile", () => {
    state = { isPending: true, isError: false, error: null, variables: "4x6" };
    render(<LabelsPart order={order({})} />);
    expect(screen.getByRole("button", { name: "Preparing labels" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Print on A4" })).toBeDisabled();
  });
});

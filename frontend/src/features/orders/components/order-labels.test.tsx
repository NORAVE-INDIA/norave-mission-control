import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { ApiError } from "@/lib/api/client";

import type { OrderDetail } from "../api/schemas";
import { GiftPart, LabelsPart } from "./order-labels";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
const mutate = vi.fn();
let state: { isPending: boolean; isError: boolean; error: unknown; variables?: string } = { isPending: false, isError: false, error: null };
vi.mock("../api/hooks", () => ({ usePieceLabels: () => ({ mutate, ...state }), useGiftCard: () => ({ mutate, ...state }) }));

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

describe("GiftPart", () => {
  const gift = (over: Partial<OrderDetail>) => order({ gift: true, gift_note: "Happy birthday,\nwith love", gift_has_note: true, gift_printable: true, ...over });

  it("is not shown for an order that is not a gift", () => {
    const { container } = render(<GiftPart order={order({ gift: false })} />);
    expect(container).toBeEmptyDOMElement();
  });

  it("shows the note as written and prints its card for the people who pack", () => {
    granted = ["orders.view", "orders.view_contact", "orders.fulfil"];
    render(<GiftPart order={gift({})} />);
    expect(screen.getByText(/No prices go in the box/)).toBeInTheDocument();
    expect(screen.getByText((_, el) => el?.tagName === "BLOCKQUOTE" && el.textContent === "Happy birthday,\nwith love")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Print the gift card" }));
    expect(mutate).toHaveBeenCalledTimes(1);
  });

  it("tells a role that may not read gift notes why, and prints nothing", () => {
    granted = ["orders.view"];
    render(<GiftPart order={gift({ gift_note: "" })} />);
    expect(screen.getByText(/Only owners, admins, operations and finance read gift notes/)).toBeInTheDocument();
    expect(screen.getByText(/Only owners, admins and operations print the gift card/)).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("finance reads the note but does not print the card", () => {
    granted = ["orders.view", "orders.view_contact"];
    render(<GiftPart order={gift({})} />);
    expect(screen.getByText(/Happy birthday/)).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("a gift without a note has no card, and a cancelled gift prints none", () => {
    granted = ["orders.view", "orders.view_contact", "orders.fulfil"];
    const { unmount } = render(<GiftPart order={gift({ gift_note: "", gift_has_note: false })} />);
    expect(screen.getByText("It came without a note, so there is no card to print.")).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
    unmount();
    render(<GiftPart order={gift({ status: "cancelled" })} />);
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("an exchange for a gift says its card went in the first box", () => {
    render(<GiftPart order={gift({ gift_note: "", gift_has_note: false, exchange_of_id: "o0" })} />);
    expect(screen.getByText("An exchange for a gift: its card went in the first box.")).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("says up front when the note cannot print, so the card is written by hand", () => {
    granted = ["orders.view", "orders.view_contact", "orders.fulfil"];
    render(<GiftPart order={gift({ gift_note: "ਜਨਮਦਿਨ ਮੁਬਾਰਕ 🎁", gift_printable: false })} />);
    expect(screen.getByText(/such as Punjabi, so write this card by hand/)).toBeInTheDocument();
    expect(screen.getByText("ਜਨਮਦਿਨ ਮੁਬਾਰਕ 🎁")).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("shows the server's refusal in plain words", () => {
    granted = ["orders.view", "orders.view_contact", "orders.fulfil"];
    state = { isPending: false, isError: true, error: new ApiError(422, "NOTE_CANNOT_PRINT", "The card prints English letters and their accents only. This note has an emoji or another script, such as Punjabi. Write this card by hand.") };
    render(<GiftPart order={gift({})} />);
    expect(screen.getByRole("alert")).toHaveTextContent("Write this card by hand");
  });
});

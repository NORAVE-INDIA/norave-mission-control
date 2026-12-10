import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/lib/api/client";

import type { ReturnPieceMatch } from "../api/schemas";
import { ReturnScan } from "./return-scan";

const find = vi.fn<(code: string) => Promise<{ items: ReturnPieceMatch[] }>>();
vi.mock("../api/hooks", () => ({ findReturnPieces: (code: string) => find(code) }));
vi.mock("@/components/shared/barcode-scanner", () => ({ BarcodeScanner: () => null }));

const match = (over: Partial<ReturnPieceMatch> = {}): ReturnPieceMatch => ({
  order_id: "o1", order_number: "NRV-1001", number: "R-1001", line: "l1", name: "Ranch Belt", size: "M", colour: "Brown", left: 1, ...over,
});
const type = (code: string) => {
  fireEvent.change(screen.getByLabelText("Barcode of the returned piece"), { target: { value: code } });
  fireEvent.click(screen.getByRole("button", { name: "Find" }));
};

describe("scanning a returned piece", () => {
  beforeEach(() => find.mockReset());

  it("opens the order when one request waits for that piece", async () => {
    find.mockResolvedValue({ items: [match()] });
    const onOpen = vi.fn();
    render(<ReturnScan onOpen={onOpen} />);
    type(" 2000001234567 ");
    await waitFor(() => expect(onOpen).toHaveBeenCalledWith("o1"));
    expect(find).toHaveBeenCalledWith("2000001234567");
    // A scanner gun types into this box: the next piece must not be added to the last one's number.
    expect(screen.getByLabelText("Barcode of the returned piece")).toHaveValue("");
  });

  it("lists every request when several wait for that size, oldest first, each opening its order", async () => {
    find.mockResolvedValue({ items: [match(), match({ order_id: "o2", order_number: "NRV-1002", number: "R-1004", left: 2 })] });
    const onOpen = vi.fn();
    render(<ReturnScan onOpen={onOpen} />);
    type("2000001234567");
    fireEvent.click(await screen.findByRole("button", { name: /NRV-1002, return R-1004/ }));
    expect(onOpen).toHaveBeenCalledWith("o2");
    expect(screen.getByText(/2 to check/)).toBeInTheDocument();
  });

  it("says so plainly when no return waits for it, or the number is wrong", async () => {
    find.mockResolvedValueOnce({ items: [] });
    render(<ReturnScan onOpen={() => {}} />);
    type("2000001234567");
    expect(await screen.findByText("No return waiting to be checked in has this piece.")).toBeInTheDocument();
    // Kept to correct a typo, and chosen whole so the next scan replaces it.
    const box = screen.getByLabelText<HTMLInputElement>("Barcode of the returned piece");
    expect(box).toHaveValue("2000001234567");
    expect([box.selectionStart, box.selectionEnd]).toEqual([0, 13]);
    find.mockRejectedValueOnce(new ApiError(422, "BAD_BARCODE", "This number has a typo. Check the label again."));
    type("2000001234568");
    expect(await screen.findByText("This number has a typo. Check the label again.")).toBeInTheDocument();
  });

  it("asks for a number before it looks", () => {
    render(<ReturnScan onOpen={() => {}} />);
    fireEvent.click(screen.getByRole("button", { name: "Find" }));
    expect(find).not.toHaveBeenCalled();
    expect(screen.getByText("Scan the barcode, or type the number under the stripes.")).toBeInTheDocument();
  });
});

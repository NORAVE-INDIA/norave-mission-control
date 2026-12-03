import { act, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";

import { ApiError } from "@/lib/api/client";

import { ArrivalScan, arrivalIndex } from "./arrival-scan";

// The camera stands in: a test calls the scanner's onRead as a read would.
let read: (code: string) => void = () => {};
vi.mock("@/components/shared/barcode-scanner", () => ({
  BarcodeScanner: ({ onRead, children }: { onRead: (c: string) => void; children?: ReactNode }) => {
    read = onRead;
    return <div>{children}</div>;
  },
}));
const lookup = vi.fn();
vi.mock("@/features/catalog/lib/find-barcode", () => ({ lookupBarcode: (c: string) => lookup(c) }));

const SIZES = [
  { variant_id: "m", size: "M", colour: "Tan", sku: "NRV-M", held: 2 },
  { variant_id: "l", size: "L", colour: "Tan", sku: "NRV-L", held: 0 },
];

describe("count arrival by scanning", () => {
  it("finds a piece's size in the batch", () => {
    expect(arrivalIndex(SIZES, "l")).toBe(1);
    expect(arrivalIndex(SIZES, "x")).toBe(-1);
  });

  it("counts a piece of the batch on its size, and names one that is not in it", async () => {
    const onCount = vi.fn(() => 3);
    render(<ArrivalScan sizes={SIZES} counts={[2, 0]} fresh={false} open onClose={() => {}} onCount={onCount} onTakeOff={() => 1} />);
    lookup.mockResolvedValueOnce({ variant_id: "m", product_name: "Ranch Hat" });
    act(() => read("4006381333931"));
    await waitFor(() => expect(screen.getByRole("log")).toHaveTextContent("M, Tan: 3 counted"));
    expect(onCount).toHaveBeenCalledWith(0);

    lookup.mockResolvedValueOnce({ variant_id: "other", product_name: "Chelsea Boot" });
    act(() => read("2000000000015"));
    await waitFor(() => expect(screen.getByRole("log")).toHaveTextContent("Chelsea Boot, which is not in this batch"));
    expect(onCount).toHaveBeenCalledTimes(1);

    lookup.mockRejectedValueOnce(new ApiError(404, "NOT_FOUND", "nope"));
    act(() => read("2000000000022"));
    await waitFor(() => expect(screen.getByRole("log")).toHaveTextContent("not in Mission Control"));
  });
});

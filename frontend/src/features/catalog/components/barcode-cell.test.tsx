import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { variant } from "../test/fixtures";
import { BarcodeCell } from "./barcode-cell";

afterEach(() => vi.unstubAllGlobals());

function show(over: Record<string, unknown> = {}, canGive = true) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
      <BarcodeCell productId="p1" variant={variant(over)} canGive={canGive} />
    </QueryClientProvider>,
  );
}

describe("BarcodeCell", () => {
  it("shows a set barcode locked, grouped as printed, with its kind and Copy, and no box to change it", () => {
    show({ barcode: { code: "2000000000015", kind: "inhouse" } });
    expect(screen.getByLabelText("Barcode 2000000000015, locked")).toHaveTextContent("2 000000 000015");
    expect(screen.getByText("In-house")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Copy" })).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
  });

  it("says a wrong last digit as soon as the number is long enough", async () => {
    const user = userEvent.setup();
    show();
    await user.type(screen.getByLabelText("Barcode"), "4006381333932");
    expect(screen.getByRole("alert")).toHaveTextContent("This number has a typo. Check the label again.");
  });

  it("sends the clean code, and Make in-house asks the server for one", async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn<(url: string, init: RequestInit) => Promise<Response>>(() => Promise.resolve(new Response(JSON.stringify({ code: "4006381333931", kind: "gs1" }), { status: 200 })));
    vi.stubGlobal("fetch", fetchMock);
    show();
    await user.type(screen.getByLabelText("Barcode"), "400 6381 333931");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await user.click(screen.getByRole("button", { name: "Make in-house" }));
    const bodies = fetchMock.mock.calls.map((c) => JSON.parse(String(c[1].body)));
    expect(bodies[0]).toEqual({ code: "4006381333931" });
    expect(bodies[1]).toEqual({ inhouse: true });
  });

  it("tells a role that cannot add barcodes why, with no box", () => {
    show({}, false);
    expect(screen.getByText(/Owners, admins, editors and operations add barcodes/)).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
  });
});

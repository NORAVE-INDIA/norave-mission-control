import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/components/shared/barcode-scanner", () => ({ BarcodeScanner: () => null }));

import { ChangeBarcodeDialog } from "./change-barcode-dialog";

function setup(onDone = vi.fn()) {
  const fetch = vi.fn<(url: string, init?: RequestInit) => Promise<Response>>(() => Promise.resolve(new Response(JSON.stringify({ code: "2000000003597", kind: "inhouse" }), { status: 200 })));
  vi.stubGlobal("fetch", fetch);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ChangeBarcodeDialog open variantId="v1" current="2000000000596" onClose={() => {}} onDone={onDone} />
    </QueryClientProvider>,
  );
  return { user: userEvent.setup(), fetch, onDone };
}
const sent = (fetch: ReturnType<typeof vi.fn>) => fetch.mock.calls.filter(([u]) => String(u).includes("/barcode/change"));

afterEach(() => vi.unstubAllGlobals());

describe("ChangeBarcodeDialog", () => {
  it("asks for the last 4 digits and a real GS1 code before sending anything", async () => {
    const { user, fetch } = setup();
    await user.type(screen.getByLabelText("GS1 code"), "4006381333932");
    await user.click(screen.getByRole("button", { name: "Replace barcode" }));
    expect(await screen.findByText("Type the last 4 digits of the barcode now.")).toBeInTheDocument();
    expect(screen.getByText(/typo/)).toBeInTheDocument();
    expect(sent(fetch)).toHaveLength(0);
  });

  it("needs a note when the reason is Other", async () => {
    const { user, fetch } = setup();
    await user.click(screen.getByRole("radio", { name: "None" }));
    await user.type(screen.getByLabelText("Last 4 digits of the barcode now"), "0596");
    await user.click(screen.getByRole("combobox", { name: "Why the barcode changes" }));
    await user.click(await screen.findByRole("option", { name: "Other" }));
    await user.click(screen.getByRole("button", { name: "Retire barcode" }));
    expect(await screen.findByText("Say why the barcode changes.")).toBeInTheDocument();
    expect(sent(fetch)).toHaveLength(0);
  });

  it("sends a new in-house code with the reason and digits, and says what to do next", async () => {
    const { user, fetch, onDone } = setup();
    await user.click(screen.getByRole("radio", { name: "New in-house" }));
    await user.type(screen.getByLabelText("Last 4 digits of the barcode now"), "05a96");
    await user.click(screen.getByRole("button", { name: "Replace barcode" }));
    await waitFor(() => expect(sent(fetch)).toHaveLength(1));
    expect(JSON.parse(String(sent(fetch)[0][1]?.body))).toEqual({ reason: "moved_to_gs1", note: "", last4: "0596", code: "", inhouse: true, retire: false });
    await waitFor(() => expect(onDone).toHaveBeenCalledWith("The barcode is now 2 000000 003597. Reprint this size's labels."));
  });
});

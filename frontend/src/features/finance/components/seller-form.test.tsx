import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { SellerForm } from "./seller-form";
import { sellerPage } from "./seller-fixtures";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/finance/seller", useSearchParams: () => new URLSearchParams() }));

function show(canManage: boolean, seller = sellerPage()) {
  const onSaved = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <SellerForm seller={seller} canManage={canManage} onSaved={onSaved} />
    </QueryClientProvider>,
  );
  return { onSaved };
}

afterEach(() => vi.unstubAllGlobals());

describe("SellerForm", () => {
  it("is read only for someone without seller.manage", () => {
    show(false);
    expect(screen.getByLabelText("Legal name")).toBeDisabled();
    expect(screen.getByLabelText("GSTIN")).toBeDisabled();
    expect(screen.getByLabelText("Legal name")).toHaveValue("Test Legal");
    expect(screen.queryByRole("button", { name: "Save new version" })).not.toBeInTheDocument();
    expect(screen.getByText("Only the owner can change these details.")).toBeInTheDocument();
  });

  it("puts the default terms back after asking, only for people who may change them (Phase D)", async () => {
    const user = userEvent.setup();
    show(true);
    // The footer and title already hold their defaults in the fixture? The footer is empty, so it offers its default.
    expect(screen.getByRole("button", { name: "Restore the default Footer line" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Restore the default Their title" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Restore the default Terms" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Restore default" }));
    expect(screen.getByLabelText("Terms")).toHaveValue("Prices include GST.\nEvery piece is checked by hand before it leaves us.");
    expect(screen.queryByRole("button", { name: "Restore the default Terms" })).toBeNull();
  });

  it("offers no Restore default to someone without seller.manage", () => {
    show(false);
    expect(screen.queryByRole("button", { name: /restore the default/i })).toBeNull();
  });

  it("lets the owner edit and save", () => {
    show(true);
    expect(screen.getByLabelText("Legal name")).toBeEnabled();
    expect(screen.getByRole("button", { name: "Save new version" })).toBeEnabled();
  });

  it("shows the field errors from a 422 and clears one when its field is edited", async () => {
    const user = userEvent.setup();
    stubApi([() => error(422, "VALIDATION", "Please check the highlighted fields.", { gstin: "That GSTIN is not valid.", pincode: "A PIN code has 6 digits and does not start with 0." })]);
    show(true);
    await user.click(screen.getByRole("button", { name: "Save new version" }));
    expect(await screen.findByText("That GSTIN is not valid.")).toBeInTheDocument();
    expect(screen.getByText("A PIN code has 6 digits and does not start with 0.")).toBeInTheDocument();
    expect(screen.getByLabelText("GSTIN")).toHaveAttribute("aria-invalid", "true");

    // The GSTIN box is already full (15 characters), so clear it before typing.
    await user.clear(screen.getByLabelText("GSTIN"));
    await user.type(screen.getByLabelText("GSTIN"), "27AAPFU0939F1ZV");
    expect(screen.queryByText("That GSTIN is not valid.")).not.toBeInTheDocument();
    expect(screen.getByLabelText("GSTIN")).toHaveAttribute("aria-invalid", "false");
    // The other field's message stays until it is edited too.
    expect(screen.getByText("A PIN code has 6 digits and does not start with 0.")).toBeInTheDocument();
  });

  it("shows a plain message when the save fails without field errors", async () => {
    const user = userEvent.setup();
    stubApi([() => error(403, "STEP_UP_REQUIRED", "Please enter a fresh code from your authenticator app.")]);
    show(true);
    await user.click(screen.getByRole("button", { name: "Save new version" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("That did not save. Please enter a fresh code from your authenticator app.");
  });

  it("saves the form and reports the new version", async () => {
    const user = userEvent.setup();
    const saved = sellerPage({ version: 4 });
    const { calls } = stubApi([(u, init) => (u.endsWith("/v1/finance/seller") && init.method === "PUT" ? [200, saved] : undefined)]);
    const { onSaved } = show(true);
    await user.click(screen.getByRole("button", { name: "Save new version" }));
    await waitFor(() => expect(onSaved).toHaveBeenCalledWith("Saved as version 4. Invoices issued before keep their old details."));
    expect(JSON.parse(String(calls[0].init.body))).toMatchObject({ legal_name: "Test Legal", gstin: "27AAPFU0939F1ZV", series_prefix: "NRV" });
  });

  it("says nothing changed when the version stays the same", async () => {
    const user = userEvent.setup();
    stubApi([() => [200, sellerPage({ version: 3 })]]);
    const { onSaved } = show(true);
    await user.click(screen.getByRole("button", { name: "Save new version" }));
    await waitFor(() => expect(onSaved).toHaveBeenCalledWith("Nothing changed."));
  });

  it("shows the next invoice number as saved, and a preview that follows the series letters", async () => {
    const user = userEvent.setup();
    show(true);
    expect(screen.getByText("NRV/26-27/00007")).toBeInTheDocument();
    const letters = screen.getByLabelText("Series letters");
    await user.clear(letters);
    await user.type(letters, "abc");
    expect(letters).toHaveValue("ABC");
    expect(screen.getByText("ABC/26-27/00001")).toBeInTheDocument();
    expect(screen.queryByText("NRV/26-27/00007")).not.toBeInTheDocument();
    // Going back to the saved letters shows the real next number again.
    await user.clear(letters);
    await user.type(letters, "NRV");
    expect(screen.getByText("NRV/26-27/00007")).toBeInTheDocument();
  });

  it("falls back to NRV in the preview while the letters are empty", async () => {
    const user = userEvent.setup();
    show(true, sellerPage({ series_prefix: "ABC" }));
    await user.clear(screen.getByLabelText("Series letters"));
    expect(screen.getByText("NRV/26-27/00001")).toBeInTheDocument();
  });

  it("shows the state from the GSTIN", () => {
    show(true);
    expect(screen.getByText("PAN AAPFU0939F, state 27 Maharashtra")).toBeInTheDocument();
  });
});

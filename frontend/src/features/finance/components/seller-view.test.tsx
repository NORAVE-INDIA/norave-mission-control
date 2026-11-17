import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { stubApi, type Reply } from "@/test/api-mock";

import { SellerView } from "./seller-view";
import { sellerPage } from "./seller-fixtures";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({
  useSession: () => ({ can: (p: string) => granted.includes(p) }),
}));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/finance/seller", useSearchParams: () => new URLSearchParams() }));

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <SellerView />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  granted = ["seller.view"];
});
afterEach(() => vi.unstubAllGlobals());

describe("SellerView", () => {
  it("shows a skeleton while loading", () => {
    stubApi([() => new Promise<Reply>(() => undefined)]);
    show();
    expect(screen.getByLabelText("Loading")).toHaveAttribute("aria-busy", "true");
  });

  it("is read only for a viewer without seller.manage, with the version history", async () => {
    stubApi([() => [200, sellerPage()]]);
    show();
    expect(await screen.findByLabelText("Legal name")).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save new version" })).not.toBeInTheDocument();
    expect(screen.getByText("Version 3, NORAVE, 27AAPFU0939F1ZV")).toBeInTheDocument();
  });

  it("lets the owner save", async () => {
    granted = ["seller.view", "seller.manage"];
    stubApi([() => [200, sellerPage()]]);
    show();
    expect(await screen.findByRole("button", { name: "Save new version" })).toBeEnabled();
  });

  it("tells the owner to fill it in before the first invoice, and others that the owner has not", async () => {
    granted = ["seller.view", "seller.manage"];
    stubApi([() => [200, sellerPage(null)]]);
    show();
    expect(await screen.findByText("Fill these in once before the first invoice.")).toBeInTheDocument();
  });

  it("tells a non owner the details are not filled in yet", async () => {
    stubApi([() => [200, sellerPage(null)]]);
    show();
    expect(await screen.findByText("The owner has not filled these in yet.")).toBeInTheDocument();
  });

  it("offers Try again when it does not load", async () => {
    stubApi([() => [500, { error: { code: "INTERNAL", message: "Something went wrong." } }]]);
    show();
    expect(await screen.findByText("The seller details did not load")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });
});

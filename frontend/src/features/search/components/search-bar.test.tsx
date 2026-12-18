import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const push = vi.fn();
let allowed: (p: string) => boolean = () => true;
vi.mock("next/navigation", () => ({ useRouter: () => ({ push }), usePathname: () => "/" }));
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: (p: string) => allowed(p) }) }));
vi.mock("@/components/shared/barcode-scanner", () => ({
  BarcodeScanner: ({ open, onClose }: { open: boolean; onClose: () => void }) => (open ? <button onClick={onClose}>Close camera</button> : null),
}));

import { openSearch } from "../lib/open-search";
import { SearchBar } from "./search-bar";

const groups = {
  groups: [
    {
      kind: "products",
      label: "Products",
      hits: [{ id: "p1", title: "Ranch Felt Cowboy Hat", subtitle: "Live", href: "/products/p1", children: [{ id: "v1", title: "M", subtitle: "NRV-HAT-M", href: "/products/p1#variants", children: null }] }],
    },
  ],
};

function setup() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <SearchBar />
    </QueryClientProvider>,
  );
  return userEvent.setup();
}

beforeEach(() => {
  push.mockClear();
  allowed = () => true;
  vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response(JSON.stringify(groups), { status: 200 }))));
});
afterEach(() => vi.unstubAllGlobals());

describe("SearchBar", () => {
  it("opens with Ctrl K and finds records with their sizes nested under them", async () => {
    const user = setup();
    await user.keyboard("{Control>}k{/Control}");
    await user.type(await screen.findByRole("combobox"), "ranch");
    const product = await screen.findByRole("option", { name: /Ranch Felt Cowboy Hat/ });
    expect(screen.getByRole("option", { name: /NRV-HAT-M/ })).toBeInTheDocument();
    expect(product).toHaveAttribute("aria-selected", "true");
  });

  it("moves with the arrows and opens with Enter", async () => {
    const user = setup();
    act(() => openSearch());
    await user.type(await screen.findByRole("combobox"), "ranch");
    await screen.findByRole("option", { name: /NRV-HAT-M/ });
    await user.keyboard("{ArrowDown}{Enter}");
    expect(push).toHaveBeenCalledWith("/products/p1#variants");
  });

  it("finds a card inside a page, nested under its page, with a typo", async () => {
    const user = setup();
    act(() => openSearch());
    await user.type(await screen.findByRole("combobox"), "anouncement");
    const pages = await screen.findByRole("group", { name: "Pages" });
    expect(within(pages).getByRole("option", { name: /^SiteStore look$/ })).toBeInTheDocument();
    expect(within(pages).getByRole("option", { name: /Announcement bar/ })).toBeInTheDocument();
  });

  it("never lists a page the role may not open", async () => {
    allowed = (p) => p !== "vault.view";
    const user = setup();
    act(() => openSearch());
    await user.type(await screen.findByRole("combobox"), "vault");
    await waitFor(() => expect(screen.queryByRole("group", { name: "Pages" })).not.toBeInTheDocument());
  });

  it("offers a typed barcode first", async () => {
    const user = setup();
    act(() => openSearch());
    await user.type(await screen.findByRole("combobox"), "2000000000015");
    expect(await screen.findByRole("option", { name: /Open the size with barcode 2 000000 000015/ })).toBeInTheDocument();
  });

  it("closes everything when the camera opened from the top bar is closed", async () => {
    const user = setup();
    act(() => openSearch({ scan: true }));
    await user.click(await screen.findByRole("button", { name: "Close camera" }));
    expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
  });

  it("says why when a handheld scan is not a barcode it reads", async () => {
    setup();
    act(() => openSearch({ text: "1234567890", note: "That scan is not a barcode Mission Control reads." }));
    expect(await screen.findByRole("status")).toHaveTextContent("not a barcode");
    expect(screen.getByRole("combobox")).toHaveValue("1234567890");
  });

  it("opens again empty, never showing the last search", async () => {
    const user = setup();
    act(() => openSearch());
    await user.type(await screen.findByRole("combobox"), "ranch");
    await screen.findByRole("option", { name: /Ranch Felt Cowboy Hat/ });
    await user.keyboard("{Escape}");
    act(() => openSearch());
    expect(await screen.findByRole("combobox")).toHaveValue("");
    expect(screen.queryByRole("option")).not.toBeInTheDocument();
  });
});

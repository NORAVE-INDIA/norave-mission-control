import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";
import { linksRoute, pickStorePage } from "@/test/store-link";

import { fieldProps } from "./form-field";
import { findTarget, StoreLinkField } from "./store-link-field";

function Field({ start, optional, onPicked }: { start: string; optional?: boolean; onPicked?: (href: string) => void }) {
  const [href, setHref] = useState(start);
  return (
    <>
      <label htmlFor="goes-to">Goes to</label>
      <StoreLinkField
        field={fieldProps("goes-to")}
        value={href}
        optional={optional}
        outside
        onChange={(next) => {
          setHref(next);
          onPicked?.(next);
        }}
      />
    </>
  );
}

function show(ui: React.ReactNode) {
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{ui}</QueryClientProvider>);
}

afterEach(() => vi.unstubAllGlobals());

describe("StoreLinkField", () => {
  it("shows the chosen page by its name, not its address", async () => {
    stubApi([linksRoute()]);
    show(<Field start="/products/classic-leather-belt" />);
    expect(await screen.findByText("Classic Leather Belt")).toBeInTheDocument();
    expect(screen.queryByText(/not on the store now/)).not.toBeInTheDocument();
  });

  it("warns when the chosen page is no longer on the store, like the footer link to a hidden gift set", async () => {
    stubApi([linksRoute()]);
    show(<Field start="/products/belt-and-wallet-gift-set" />);
    expect(await screen.findByText(/belt-and-wallet-gift-set is not on the store now/)).toBeInTheDocument();
  });

  it("finds a page by name and hands back its address", async () => {
    const user = userEvent.setup();
    const picked = vi.fn();
    stubApi([linksRoute()]);
    show(<Field start="" onPicked={picked} />);
    await user.click(screen.getByLabelText("Goes to"));
    const dialog = await screen.findByRole("dialog", { name: "Where this link goes" });
    await user.type(within(dialog).getByLabelText("Search the store pages"), "ranch");
    expect(within(dialog).queryByRole("button", { name: /^Classic Leather Belt/ })).not.toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: /^Ranch Hat/ }));
    expect(picked).toHaveBeenCalledWith("/products/ranch-hat");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("marks the page chosen now in the list", async () => {
    const user = userEvent.setup();
    stubApi([linksRoute()]);
    show(<Field start="/collections/cowboy-hats#top" />);
    await user.click(await screen.findByLabelText("Goes to"));
    const dialog = await screen.findByRole("dialog", { name: "Where this link goes" });
    expect(await within(dialog).findByRole("button", { name: /^Cowboy hats/ })).toHaveAttribute("aria-pressed", "true");
  });

  it("lets an optional link be taken away", async () => {
    const user = userEvent.setup();
    const picked = vi.fn();
    stubApi([linksRoute()]);
    show(<Field start="/shop" optional onPicked={picked} />);
    await pickStorePage(user, screen.getByLabelText("Goes to"), "Home");
    expect(picked).toHaveBeenLastCalledWith("/");
    await user.click(screen.getByLabelText("Goes to"));
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "No link" }));
    expect(picked).toHaveBeenLastCalledWith("");
  });

  it("matches a page with or without its #part, query or end slash", () => {
    const targets = [{ kind: "product" as const, label: "Belt", href: "/products/belt" }, { kind: "page" as const, label: "Home", href: "/" }];
    expect(findTarget(targets, "/products/belt/?utm_source=x#size")?.label).toBe("Belt");
    expect(findTarget(targets, "/")?.label).toBe("Home");
    expect(findTarget(targets, "/products/bel")).toBeUndefined();
  });
});

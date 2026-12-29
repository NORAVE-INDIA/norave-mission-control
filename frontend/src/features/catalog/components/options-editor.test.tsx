import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { product, variant } from "../test/fixtures";
import { OptionsEditor } from "./options-editor";

afterEach(() => vi.unstubAllGlobals());

describe("OptionsEditor", () => {
  it("offers a size and colour that was archived, with its old SKU, and sends no new SKU for it", async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn(() => Promise.resolve(new Response(JSON.stringify({ created: [], existing: 0 }), { status: 200 })));
    vi.stubGlobal("fetch", fetchMock);
    const p = product({ options: { sizes: ["M"], colours: ["Tan"] }, variants: [variant({ id: "old", sku: "NRV-HAT-M-TAN", size: "M", colour: "Tan", status: "archived" })] });
    render(
      <QueryClientProvider client={new QueryClient()}>
        <OptionsEditor product={p} disabled={false} onDone={() => {}} />
      </QueryClientProvider>,
    );
    expect(screen.getByLabelText("SKU for M Tan")).toHaveValue("NRV-HAT-M-TAN");
    expect(screen.getByText("Was archived. It comes back with this SKU.")).toBeInTheDocument();
    expect(screen.queryByText("Another variant already has this SKU.")).not.toBeInTheDocument();
    const create = screen.getByRole("button", { name: "Create variant" });
    expect(create).toBeEnabled();
    await user.click(create);
    const sent = () => (fetchMock.mock.calls as unknown as [string, RequestInit][]).find(([url]) => url.includes("/variants/generate"));
    await waitFor(() => expect(sent()).toBeDefined());
    const [, init] = sent() as [string, RequestInit];
    expect(JSON.parse(String(init.body))).toMatchObject({ sizes: ["M"], colours: ["Tan"], skus: {} });
  });
});

describe("Fill from a size chart", () => {
  it("offers a women's piece her boots and not his, and fills the sizes from the one picked", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response(JSON.stringify({ items: [] }), { status: 200 }))));
    render(
      <QueryClientProvider client={new QueryClient()}>
        <OptionsEditor product={product({ made_for: "women", uses_colour: false, options: { sizes: [], colours: [] }, variants: [] })} disabled={false} onDone={() => {}} />
      </QueryClientProvider>,
    );
    await user.click(screen.getByRole("button", { name: "Fill from a size chart" }));
    const panel = await screen.findByRole("dialog", { name: "Sizes from a chart" });
    expect(within(panel).queryByRole("button", { name: /^Boots by UK size/ })).not.toBeInTheDocument();
    await user.click(within(panel).getByRole("button", { name: /^Women's boots by UK size/ }));
    expect(await screen.findByRole("button", { name: "Remove size 3" })).toBeInTheDocument();
    expect(screen.getByText("6 variants will be created")).toBeInTheDocument();
  });
});

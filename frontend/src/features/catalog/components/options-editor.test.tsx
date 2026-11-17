import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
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
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toContain("/variants/generate");
    expect(JSON.parse(String(init.body))).toMatchObject({ sizes: ["M"], colours: ["Tan"], skus: {} });
  });
});

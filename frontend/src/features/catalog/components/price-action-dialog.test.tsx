import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { PriceActionDialog } from "./price-action-dialog";

afterEach(() => vi.unstubAllGlobals());

describe("PriceActionDialog", () => {
  it("keeps the confirm button off until the scheduled change is found", async () => {
    vi.stubGlobal("fetch", vi.fn(() => new Promise(() => {})));
    render(
      <QueryClientProvider client={new QueryClient()}>
        <PriceActionDialog action={{ kind: "cancel", productId: "p1", variant: { id: "v1", label: "M" } }} onClose={vi.fn()} onDone={vi.fn()} />
      </QueryClientProvider>,
    );
    await waitFor(() => expect(screen.getByRole("button", { name: "Cancel change" })).toBeDisabled());
  });
});

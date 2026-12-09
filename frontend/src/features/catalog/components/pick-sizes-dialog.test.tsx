import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import type { CodeTarget } from "../api/discounts";
import { PickSizesDialog } from "./pick-sizes-dialog";

afterEach(() => vi.unstubAllGlobals());

const items = ["S", "M", "L"].map((l, i) => ({
  product_id: "p1", product_name: "Belt and wallet gift set", variant_id: `v${i}`, label: l, price_paise: 249900, thumb_url: "https://media.test/p1.webp",
}));

/** The picker with what it chose kept, as the code sheet keeps it. */
function Picker({ onChange }: { onChange: (t: CodeTarget[]) => void }) {
  const [chosen, setChosen] = useState<CodeTarget[]>([]);
  return (
    <PickSizesDialog
      open
      onOpenChange={() => {}}
      chosen={chosen}
      onChange={(t) => {
        setChosen(t);
        onChange(t);
      }}
    />
  );
}

describe("choosing what a code covers", () => {
  it("shows each product's photo, the card takes every size, and a size taps on and off", async () => {
    stubApi([(url) => (url.includes("/v1/discounts/pickable") ? [200, { items }] : undefined)]);
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <QueryClientProvider client={new QueryClient()}>
        <Picker onChange={onChange} />
      </QueryClientProvider>,
    );
    const card = await screen.findByRole("checkbox", { name: "Every size of Belt and wallet gift set" });
    expect(document.querySelector('img[src="https://media.test/p1.webp"]')).not.toBeNull();

    // A size on, a second size on, then the first one off again.
    await user.click(screen.getByRole("checkbox", { name: /^S/ }));
    await user.click(screen.getByRole("checkbox", { name: /^M/ }));
    expect(card).toHaveAttribute("aria-checked", "mixed");
    expect(screen.getByText("2 of 3 sizes")).toBeInTheDocument();
    await user.click(screen.getByRole("checkbox", { name: /^S/ }));
    expect(screen.getByRole("checkbox", { name: /^S/ })).toHaveAttribute("aria-checked", "false");
    expect(onChange).toHaveBeenLastCalledWith([expect.objectContaining({ variant_id: "v1" })]);

    // The card takes every size, now and later; tapped again, it takes them all off.
    await user.click(card);
    expect(onChange).toHaveBeenLastCalledWith([expect.objectContaining({ product_id: "p1", variant_id: "" })]);
    expect(screen.getAllByRole("checkbox", { checked: true })).toHaveLength(4);
    await user.click(card);
    expect(onChange).toHaveBeenLastCalledWith([]);
    expect(screen.getByText("Nothing chosen yet.")).toBeInTheDocument();
  });
});

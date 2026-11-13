import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import type { ClothingItem } from "../api/trending";
import { RailShowSwitch } from "./rail-model-slot";

const base: ClothingItem = {
  product_id: "p1",
  name: "Brown Jacket",
  slug: "brown-jacket",
  status: "active",
  image_url: null,
  on_store: true,
  added_by_name: "Test Person",
  added_at: "2026-11-13T09:00:00Z",
  pictures: { hang: "hanger", front: { asset_id: "a1", thumb_url: null }, back: null, side: null },
  model: null,
  show: "pictures",
};
const withModel: ClothingItem = { ...base, model: { name: "jacket.glb", credit: "3D model by Ann, CC BY 4.0", url: "https://m.test/models/x.glb" }, show: "model" };

function mount(item: ClothingItem) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <RailShowSwitch item={item} disabled={false} />
    </QueryClientProvider>,
  );
}

afterEach(() => vi.unstubAllGlobals());

describe("RailShowSwitch", () => {
  it("cannot pick the 3D model before there is one", () => {
    stubApi([]);
    mount(base);
    expect(screen.getByRole("radio", { name: /Pictures/ })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByRole("radio", { name: /3D model/ })).toBeDisabled();
    expect(screen.getByText("Upload one below first")).toBeInTheDocument();
  });

  it("switches to the pictures when the piece has both", async () => {
    const api = stubApi([(url, init) => (url.endsWith("/v1/clothing-rail/products/p1/show") && init.method === "PUT" ? [200, { show: "pictures" }] : undefined)]);
    mount(withModel);
    expect(screen.getByRole("radio", { name: /3D model/ })).toHaveAttribute("aria-checked", "true");
    await userEvent.click(screen.getByRole("radio", { name: /Pictures/ }));
    await waitFor(() => expect(api.calls.some((c) => c.url.endsWith("/show"))).toBe(true));
    const sent = api.calls.find((c) => c.url.endsWith("/show"));
    expect(JSON.parse(String(sent?.init.body))).toEqual({ show: "pictures" });
  });

  it("says plainly when the switch did not save", async () => {
    stubApi([(url) => (url.endsWith("/show") ? error(409, "NO_RAIL_MODEL", "Upload a 3D model first, then the store can show it.") : undefined)]);
    mount(withModel);
    await userEvent.click(screen.getByRole("radio", { name: /Pictures/ }));
    expect(await screen.findByRole("alert")).toHaveTextContent("That did not switch. Upload a 3D model first, then the store can show it.");
  });
});

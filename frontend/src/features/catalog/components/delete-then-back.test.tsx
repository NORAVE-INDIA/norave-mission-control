import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { product, sessionFor } from "../test/fixtures";
import { LookEditor } from "./look-editor";
import { DeleteProductDialog } from "./product-actions";

const push = vi.fn();
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor("catalog.view", "catalog.manage", "content.edit") }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: vi.fn() }), usePathname: () => "/", useSearchParams: () => new URLSearchParams() }));

const wrap = (ui: React.ReactNode) => render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{ui}</QueryClientProvider>);

beforeEach(() => push.mockClear());
afterEach(() => vi.unstubAllGlobals());

// A page left behind stays alive, so a delete question must close itself or Back finds it open for something gone.
it("closes the product's delete question once it is deleted", async () => {
  const onOpenChange = vi.fn();
  stubApi([(_, init) => (init.method === "DELETE" ? [204, null] : undefined)]);
  wrap(<DeleteProductDialog product={product()} open onOpenChange={onOpenChange} />);
  await userEvent.setup().click(await screen.findByRole("button", { name: "Delete" }));
  await waitFor(() => expect(push).toHaveBeenCalledWith("/products"));
  expect(onOpenChange).toHaveBeenCalledWith(false);
});

it("closes the look's delete question once it is deleted", async () => {
  const user = userEvent.setup();
  const look = { id: "a", title: "Summer ride", position: 0, visible: false, asset_id: "asset-a", alt_text: "A model", image_url: null, thumb_url: null, piece_count: 0, on_store: false, can_show: true, reason: "", pins: [], updated_at: "2026-11-15T09:00:00Z" };
  stubApi([(_, init) => (init.method === "DELETE" ? [204, null] : undefined), (u) => (u.endsWith("/v1/looks/a") ? [200, look] : undefined)]);
  wrap(<LookEditor id="a" />);
  await user.click(await screen.findByRole("button", { name: /^Delete/ }));
  await user.click(await screen.findByRole("button", { name: "Delete look" }));
  await waitFor(() => expect(push).toHaveBeenCalledWith("/looks"));
  await waitFor(() => expect(screen.queryByText("Delete this look")).not.toBeInTheDocument());
});

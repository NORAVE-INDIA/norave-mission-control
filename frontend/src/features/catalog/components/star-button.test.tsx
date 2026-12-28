import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi, type Reply } from "@/test/api-mock";

import { sessionFor } from "../test/fixtures";
import { StarButton } from "./star-button";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));

const RAIL = { enabled: true, eyebrow: "Trending", heading: "On the rail", updated_by_name: "", updated_at: "2026-11-12T09:00:00Z" };
const item = (id: string, name: string) => ({ product_id: id, name, slug: id, status: "live", image_url: null, on_store: true, starred_by_name: "Test Person", starred_at: "2026-11-12T09:00:00Z" });

function rail(items: unknown[], max = 12): Reply {
  return [200, { rail: RAIL, items, max }];
}

function show(props: Partial<React.ComponentProps<typeof StarButton>> = {}) {
  const onNotice = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <StarButton id="p1" name="Ranch Hat" madeFor="men" onNotice={onNotice} {...props} />
    </QueryClientProvider>,
  );
  return { onNotice };
}

beforeEach(() => {
  granted = ["catalog.view", "catalog.manage"];
});
afterEach(() => vi.unstubAllGlobals());

describe("StarButton", () => {
  it("shows nothing without catalog.manage, and does not even ask for the rail", () => {
    granted = ["catalog.view"];
    const { fetchMock } = stubApi([(u) => (u.includes("/v1/trending") ? rail([]) : undefined)]);
    show();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("has an accessible label that names the product, and says it is not pressed", async () => {
    stubApi([(u) => (u.includes("/v1/trending") ? rail([]) : undefined)]);
    show();
    const button = await screen.findByRole("button", { name: "Star Ranch Hat for the trending rail" });
    expect(button).toHaveAttribute("aria-pressed", "false");
  });

  it("stars a product that is not starred, and says so", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(u, init) => (u.includes("/v1/trending/products/p1") && init.method === "PUT" ? [204, null] : undefined), (u) => (u.includes("/v1/trending") ? rail([]) : undefined)]);
    const { onNotice } = show();
    await user.click(await screen.findByRole("button", { name: /Star Ranch Hat/ }));
    await waitFor(() => expect(onNotice).toHaveBeenCalledWith("Ranch Hat is on the trending rail."));
    expect(calls.some((c) => c.init.method === "PUT" && c.url.endsWith("/v1/trending/products/p1"))).toBe(true);
  });

  it("takes a starred product off the rail", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(u, init) => (u.includes("/v1/trending/products/p1") && init.method === "DELETE" ? [204, null] : undefined), (u) => (u.includes("side=women") ? rail([]) : undefined), (u) => (u.includes("/v1/trending") ? rail([item("p1", "Ranch Hat")]) : undefined)]);
    const { onNotice } = show();
    const button = await screen.findByRole("button", { name: "Take Ranch Hat off the trending rail" });
    expect(button).toHaveAttribute("aria-pressed", "true");
    await user.click(button);
    await waitFor(() => expect(onNotice).toHaveBeenCalledWith("Ranch Hat is off the trending rail."));
    expect(calls.some((c) => c.init.method === "DELETE" && c.url.endsWith("/v1/trending/products/p1"))).toBe(true);
  });

  it("explains a full rail and sends nothing", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(u) => (u.includes("/v1/trending") ? rail([item("a", "A"), item("b", "B")], 2) : undefined)]);
    const { onNotice } = show();
    const button = await screen.findByRole("button", { name: "The rail holds 2. Unstar one to add Ranch Hat." });
    await user.click(button);
    expect(onNotice).toHaveBeenCalledWith("The rail holds 2. Unstar one to add another.");
    expect(calls.some((c) => c.init.method === "PUT")).toBe(false);
  });

  it("says why a save failed", async () => {
    const user = userEvent.setup();
    stubApi([(u, init) => (u.includes("/v1/trending/products/p1") && init.method === "PUT" ? error(409, "TRENDING_FULL", "The rail holds 12. Unstar one to add another.") : undefined), (u) => (u.includes("/v1/trending") ? rail([]) : undefined)]);
    const { onNotice } = show();
    await user.click(await screen.findByRole("button", { name: /Star Ranch Hat/ }));
    await waitFor(() => expect(onNotice).toHaveBeenCalledWith(expect.stringContaining("That did not save.")));
  });

  it("has a labelled variant for the editor header", async () => {
    stubApi([(u) => (u.includes("/v1/trending") ? rail([]) : undefined)]);
    show({ variant: "label" });
    expect(await screen.findByRole("button", { name: /Star Ranch Hat/ })).toHaveTextContent("Star");
  });

  it("a piece for women goes on her rail, and says so", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(u, init) => (u.includes("/v1/trending/products/p1") && init.method === "PUT" ? [204, null] : undefined), (u) => (u.includes("/v1/trending") ? rail([]) : undefined)]);
    const { onNotice } = show({ madeFor: "women" });
    await user.click(await screen.findByRole("button", { name: "Star Ranch Hat for the women's rail" }));
    await waitFor(() => expect(onNotice).toHaveBeenCalledWith("Ranch Hat is on the women's rail."));
    expect(calls.some((c) => c.init.method === "PUT" && c.url.endsWith("/v1/trending/products/p1?side=women"))).toBe(true);
  });

  it("a piece for everyone asks which rail, shows where it is and greys a full one", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([
      (u, init) => (u.includes("/v1/trending/products/p1") && init.method === "DELETE" ? [204, null] : undefined),
      (u) => (u.includes("side=women") ? rail([item("a", "A"), item("b", "B")], 2) : u.includes("/v1/trending") ? rail([item("p1", "Ranch Hat")]) : undefined),
    ]);
    const { onNotice } = show({ madeFor: "everyone" });
    await user.click(await screen.findByRole("button", { name: "Ranch Hat is on the men's rail. Choose its rails" }));
    const men = await screen.findByRole("menuitemcheckbox", { name: /Men's rail/ });
    expect(men).toHaveAttribute("aria-checked", "true");
    const women = screen.getByRole("menuitemcheckbox", { name: /Women's rail/ });
    expect(women).toHaveAttribute("aria-disabled", "true");
    expect(women).toHaveTextContent("Full. Unstar one first.");
    await user.click(men);
    await waitFor(() => expect(onNotice).toHaveBeenCalledWith("Ranch Hat is off the men's rail."));
    expect(calls.some((c) => c.init.method === "DELETE" && c.url.endsWith("/v1/trending/products/p1"))).toBe(true);
  });

  it("still offers the rail it hangs on after it was made for the other side", async () => {
    stubApi([(u) => (u.includes("side=women") ? rail([item("p1", "Ranch Hat")]) : u.includes("/v1/trending") ? rail([]) : undefined)]);
    show({ madeFor: "men" });
    expect(await screen.findByRole("button", { name: "Ranch Hat is on the women's rail. Choose its rails" })).toBeInTheDocument();
  });

  // The button has no disabled state while a save runs. The page updates at once (optimistic), so a second
  // click while the first is in flight goes through as the opposite action. This test records the wanted
  // behaviour and is expected to fail until the button is disabled while busy.
  it("is disabled while a save is running", async () => {
    const user = userEvent.setup();
    stubApi([(u, init) => (u.includes("/v1/trending/products/p1") && init.method === "PUT" ? new Promise<Reply>(() => undefined) : undefined), (u) => (u.includes("/v1/trending") ? rail([]) : undefined)]);
    show();
    await user.click(await screen.findByRole("button", { name: /Star Ranch Hat/ }));
    expect(screen.getByRole("button", { name: /Ranch Hat/ })).toBeDisabled();
  });
});

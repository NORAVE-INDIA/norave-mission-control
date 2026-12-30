import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi, type Reply } from "@/test/api-mock";

import { sessionFor } from "../test/fixtures";
import { LooksView } from "./looks-view";

let granted: string[] = [];
let address = "";
const push = vi.fn();
vi.mock("@/components/shared/media-picker", () => ({ MediaPicker: ({ open, onPick }: { open: boolean; onPick: (ids: string[]) => void }) => (open ? <button onClick={() => onPick(["photo-1"])}>Pick the photo</button> : null) }));
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: vi.fn() }), usePathname: () => "/looks", useSearchParams: () => new URLSearchParams(address) }));

const look = (id: string, title: string, o: Record<string, unknown> = {}) => ({
  id, title, position: 0, visible: false, asset_id: `asset-${id}`, alt_text: "A model", image_url: null, thumb_url: null, piece_count: 2,
  on_store: false, can_show: true, reason: "", pins: [], updated_at: "2026-11-15T09:00:00Z", ...o,
});
const page = (looks: unknown[]): Reply => [200, { looks, max: 24, max_pins: 8 }];

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <LooksView />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  address = "";
  push.mockClear();
  granted = ["catalog.view", "content.edit"];
});
afterEach(() => vi.unstubAllGlobals());

describe("LooksView", () => {
  it("shows a skeleton while loading", () => {
    stubApi([() => new Promise<Reply>(() => undefined)]);
    show();
    expect(screen.getByLabelText("Loading the lookbook")).toHaveAttribute("aria-busy", "true");
  });

  it("shows an empty state with a way to add a look", async () => {
    stubApi([() => page([])]);
    show();
    expect(await screen.findByText("No looks yet")).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: /Add a look/ }).length).toBeGreaterThan(0);
  });

  it("lists the looks in order with their product counts", async () => {
    stubApi([() => page([look("a", "Summer ride"), look("b", "", { piece_count: 1 })])]);
    show();
    const list = await screen.findByRole("list", { name: "Men's looks, in order" });
    const rows = within(list).getAllByRole("listitem");
    expect(rows[0]).toHaveTextContent("Summer ride");
    expect(rows[0]).toHaveTextContent("2 products tagged");
    expect(rows[1]).toHaveTextContent("Untitled look");
    expect(rows[1]).toHaveTextContent("1 product tagged");
    expect(within(rows[0]).getByRole("link")).toHaveAttribute("href", "/looks/a");
  });

  it("the switch shows a look and sends visible true", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([
      (u, init) => (u.endsWith("/v1/looks/a") && init.method === "PATCH" ? [200, look("a", "Summer ride", { visible: true, on_store: true })] : undefined),
      () => page([look("a", "Summer ride")]),
    ]);
    show();
    await user.click(await screen.findByRole("switch", { name: "Show Summer ride on the store" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PATCH")).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.init.method === "PATCH")?.init.body))).toEqual({ visible: true });
  });

  it("a look that cannot be shown has its switch off", async () => {
    stubApi([() => page([look("a", "Bare", { piece_count: 0, can_show: false, reason: "Tag at least one product on the photo before showing this look." })])]);
    show();
    expect(await screen.findByRole("switch", { name: "Show Bare on the store" })).toHaveAttribute("aria-disabled", "true");
  });

  it("move down sends the new order", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(u, init) => (u.endsWith("/v1/looks/order") && init.method === "PUT" ? [204, null] : undefined), () => page([look("a", "One"), look("b", "Two")])]);
    show();
    await user.click(await screen.findByRole("button", { name: "Move One down" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/looks/order"))).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/looks/order"))?.init.body))).toEqual({ ids: ["b", "a"] });
  });

  it("someone who can only view cannot add, show or move", async () => {
    granted = ["catalog.view"];
    stubApi([() => page([look("a", "One"), look("b", "Two")])]);
    show();
    expect(await screen.findByRole("switch", { name: "Show One on the store" })).toHaveAttribute("aria-disabled", "true");
    expect(screen.queryByRole("button", { name: /Add a look/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Move One down" })).not.toBeInTheDocument();
    expect(screen.getByText("Only owners, admins and editors change the looks.")).toBeInTheDocument();
  });

  it("each side lists its own looks, and one for both shows on both", async () => {
    const looks = [look("a", "Runway"), look("b", "First Light", { side: "women", kind: "scene" }), look("c", "Shared", { side: "both" })];
    stubApi([() => page(looks)]);
    show();
    const his = await screen.findByRole("list", { name: "Men's looks, in order" });
    expect(within(his).getAllByRole("link").map((l) => l.getAttribute("href"))).toEqual(["/looks/a", "/looks/c"]);
    expect(within(his).getByText("Both sides")).toBeInTheDocument();
    cleanup();
    address = "side=women";
    show();
    const hers = await screen.findByRole("list", { name: "Women's looks, in order" });
    expect(within(hers).getAllByRole("link").map((l) => l.getAttribute("href"))).toEqual(["/looks/b", "/looks/c"]);
    expect(screen.getByRole("link", { name: "Women" })).toHaveAttribute("aria-current", "page");
  });

  it("moving her looks leaves his where they are in the one order", async () => {
    address = "side=women";
    const user = userEvent.setup();
    const looks = [look("b", "First Light", { side: "women" }), look("a", "Runway"), look("c", "Long Lunch", { side: "women" })];
    const { calls } = stubApi([(u, init) => (u.endsWith("/v1/looks/order") && init.method === "PUT" ? [204, null] : undefined), () => page(looks)]);
    show();
    await user.click(await screen.findByRole("button", { name: "Move First Light down" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/looks/order"))).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/looks/order"))?.init.body))).toEqual({ ids: ["c", "a", "b"] });
  });

  it("a photo added on her side becomes a whole scene, with no cutting out", async () => {
    address = "side=women";
    const user = userEvent.setup();
    const { calls } = stubApi([(u, init) => (u.endsWith("/v1/looks") && init.method === "POST" ? [201, look("n", "", { side: "women", kind: "scene" })] : undefined), (u) => (u.endsWith("/v1/looks") ? page([look("b", "First Light", { side: "women" })]) : undefined)]);
    show();
    await screen.findByRole("list", { name: "Women's looks, in order" });
    await user.click(screen.getByRole("button", { name: /Add a look/ }));
    await user.click(await screen.findByRole("button", { name: "Pick the photo" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/looks/n"));
    expect(JSON.parse(String(calls.find((c) => c.init.method === "POST")?.init.body))).toEqual({ asset_id: "photo-1", side: "women", kind: "scene" });
  });

  it("on his side a photo with its background becomes a whole photo, with no second question", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([
      (u, init) => {
        if (!u.endsWith("/v1/looks") || init.method !== "POST") return undefined;
        return JSON.parse(String(init.body)).kind === "scene" ? [201, look("n", "", { kind: "scene" })] : error(422, "LOOK_PHOTO_NOT_CUT_OUT", "This photo has a solid background.");
      },
      (u) => (u.endsWith("/v1/looks") ? page([look("a", "Runway")]) : undefined),
    ]);
    show();
    await screen.findByRole("list", { name: "Men's looks, in order" });
    await user.click(screen.getByRole("button", { name: /Add a look/ }));
    await user.click(await screen.findByRole("button", { name: "Pick the photo" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/looks/n"));
    expect(calls.filter((c) => c.init.method === "POST").map((c) => JSON.parse(String(c.init.body)))).toEqual([{ asset_id: "photo-1" }, { asset_id: "photo-1", side: "men", kind: "scene" }]);
    expect(screen.queryByText(/The look was not added/)).not.toBeInTheDocument();
  });
});

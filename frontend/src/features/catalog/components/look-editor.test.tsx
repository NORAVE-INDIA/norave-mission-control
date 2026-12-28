import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi, type Reply } from "@/test/api-mock";

import { sessionFor } from "../test/fixtures";
import { LookEditor } from "./look-editor";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/looks/l1", useSearchParams: () => new URLSearchParams() }));
vi.mock("@/components/shared/media-picker", () => ({ MediaPicker: ({ open, max, onPick }: { open: boolean; max?: number; onPick: (ids: string[]) => void }) => (open ? <button onClick={() => onPick(["s9"])}>{`Pick up to ${max}`}</button> : null) }));

const pin = (id: string, name: string) => ({ product_id: id, name, slug: id, status: "active", x: 0.5, y: 0.4, price_paise: 149900, mrp_paise: null, image_url: null, on_store: true });
const shot = (asset_id: string, product_id: string | null, product_name = "") => ({ asset_id, product_id, product_name, image_url: `https://media.test/${asset_id}.webp`, alt_text: "", focus_x: 50, focus_y: 50 });
const LOOK = {
  id: "l1", title: "First Light", line: "Before anyone is up.", side: "women", kind: "scene", focus_x: 40, focus_y: 60, position: 0, visible: true, asset_id: "a1", alt_text: "", image_url: "https://media.test/a1.webp", thumb_url: null,
  piece_count: 2, on_store: true, can_show: true, reason: "", pins: [pin("p1", "Ranch Hat"), pin("p2", "Croc Belt")], shots: [shot("s1", "p1", "Ranch Hat"), shot("s2", null)], updated_at: "2026-12-28T09:00:00Z",
};

/** Answers with the look, and with it changed the way the change asked. */
function api(look: Record<string, unknown> = LOOK, refuse?: (url: string, init: RequestInit) => Reply | undefined) {
  let now = { ...look };
  return stubApi([
    (u, init) => (init.method && init.method !== "GET" ? refuse?.(u, init) : undefined),
    (u, init) => {
      if (!u.includes("/v1/looks/l1")) return undefined;
      const body = init.body ? JSON.parse(String(init.body)) : {};
      if (u.endsWith("/shots")) now = { ...now, shots: body.shots.map((s: { asset_id: string; product_id: string | null }) => ({ ...shot(s.asset_id, s.product_id), ...s })) };
      else if (init.method === "PATCH") now = { ...now, ...body };
      return [200, now];
    },
  ]);
}
const sent = (calls: { url: string; init: RequestInit }[], method: string) => calls.filter((c) => c.init.method === method).map((c) => JSON.parse(String(c.init.body)));

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <LookEditor id="l1" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  granted = ["catalog.view", "content.edit"];
});
afterEach(() => vi.unstubAllGlobals());

describe("LookEditor on the women's side", () => {
  it("goes back to her Lookbook, and a scene has its line, its phone framing and its closer photos", async () => {
    api();
    show();
    expect(await screen.findByRole("link", { name: "Back to the women's Lookbook" })).toHaveAttribute("href", "/looks?side=women");
    expect(screen.getByLabelText("A line under the title")).toHaveValue("Before anyone is up.");
    expect(screen.getByRole("heading", { name: "On a phone" })).toBeInTheDocument();
    expect(screen.getByText("2 of 4")).toBeInTheDocument();
    // A scene lives in her Lookbook only, so there is nothing to choose.
    expect(screen.queryByRole("radiogroup", { name: "Whose Lookbook the look is in" })).not.toBeInTheDocument();
  });

  it("the words being typed in the line stay while the title is being saved", async () => {
    const user = userEvent.setup();
    const { calls } = api();
    show();
    const title = await screen.findByLabelText("Title");
    await user.clear(title);
    await user.type(title, "Dawn");
    const line = screen.getByLabelText("A line under the title");
    await user.clear(line);
    await user.type(line, "The light comes first.");
    await waitFor(() => expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Dawn"));
    expect(screen.getByLabelText("A line under the title")).toHaveValue("The light comes first.");
    await user.tab();
    await waitFor(() => expect(sent(calls, "PATCH")).toEqual([{ title: "Dawn" }, { line: "The light comes first." }]));
  });

  it("removing, naming and adding a closer photo sends the whole list in order", async () => {
    const user = userEvent.setup();
    const { calls } = api();
    show();
    await user.click(await screen.findByRole("button", { name: "Remove closer photo 1" }));
    await waitFor(() => expect(sent(calls, "PUT")).toHaveLength(1));
    expect(sent(calls, "PUT")[0]).toEqual({ shots: [{ asset_id: "s2", product_id: null, focus_x: 50, focus_y: 50 }] });
    await waitFor(() => expect(screen.getByRole("button", { name: "Add closer photos" })).toBeEnabled());
    await user.click(screen.getByRole("button", { name: "Add closer photos" }));
    await user.click(await screen.findByRole("button", { name: "Pick up to 3" }));
    await waitFor(() => expect(sent(calls, "PUT")).toHaveLength(2));
    expect(sent(calls, "PUT")[1].shots.map((s: { asset_id: string }) => s.asset_id)).toEqual(["s2", "s9"]);
  });

  it("closer photos that could not be saved come back, with the reason", async () => {
    const user = userEvent.setup();
    api(LOOK, (u) => (u.endsWith("/shots") ? error(422, "VALIDATION", "That photo is not in the media library.") : undefined));
    show();
    await user.click(await screen.findByRole("button", { name: "Remove closer photo 1" }));
    expect(await screen.findByText(/The closer photos were not saved. That photo is not in the media library./)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Remove closer photo 2" })).toBeInTheDocument();
  });

  it("the part a phone shows opens on a tap and saves once after a run of steps", async () => {
    const user = userEvent.setup();
    const { calls } = api();
    show();
    await user.click(await screen.findByRole("button", { name: "Choose the part" }));
    const pad = await screen.findByRole("group", { name: "The part of the look a phone shows" });
    const more = within(pad).getAllByRole("button").find((b) => /focus x/i.test(b.getAttribute("aria-label") ?? "") && /(more|increase|right|up|raise)/i.test(b.getAttribute("aria-label") ?? ""));
    expect(more).toBeDefined();
    await user.click(more!);
    await user.click(more!);
    await waitFor(() => expect(sent(calls, "PATCH")).toHaveLength(1));
    expect(sent(calls, "PATCH")[0].focus_x).toBeGreaterThan(40);
    expect(sent(calls, "PATCH")[0].focus_y).toBe(60);
  });

  it("a cut-out can move to the other side, and a refusal says which piece does not fit", async () => {
    const user = userEvent.setup();
    api({ ...LOOK, kind: "cut_out", side: "men", shots: [] }, (_u, init) => (init.method === "PATCH" ? error(422, "WRONG_SIDE", "Ranch Hat is made for men, so it cannot be in a women's look.") : undefined));
    show();
    const sides = await screen.findByRole("radiogroup", { name: "Whose Lookbook the look is in" });
    await user.click(within(sides).getByRole("radio", { name: "Women" }));
    expect(await screen.findByText("Ranch Hat is made for men, so it cannot be in a women's look.")).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Closer photos" })).not.toBeInTheDocument();
  });

  it("someone who can only look sees it all and changes nothing", async () => {
    granted = ["catalog.view"];
    api();
    show();
    expect(await screen.findByLabelText("A line under the title")).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Add closer photos" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Remove closer photo 1" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Choose the part" })).not.toBeInTheDocument();
  });
});

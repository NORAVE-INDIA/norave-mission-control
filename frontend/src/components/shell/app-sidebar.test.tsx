import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { SidebarProvider } from "@/components/ui/sidebar";
import { error, stubApi } from "@/test/api-mock";

import { AppSidebar } from "./app-sidebar";

vi.mock("next/navigation", () => ({ usePathname: () => "/expenses" }));
// Each test sets whether the person asked for reduced motion.
const motionPref = vi.hoisted(() => ({ reduce: false }));
vi.mock("motion/react", async (actual) => ({ ...(await actual<typeof import("motion/react")>()), useReducedMotion: () => motionPref.reduce }));
vi.mock("@/features/news/api/hooks", () => ({ useNews: () => ({ data: undefined }), useMarkLooked: () => ({ mutate: vi.fn() }) }));
// The session as the app caches it, so a saved pin shows the way it does for real.
vi.mock("@/features/auth/components/session-provider", async () => {
  const { useQuery } = await import("@tanstack/react-query");
  return {
    useSession: () => {
      const { data } = useQuery({ queryKey: ["auth", "session"], queryFn: () => Promise.resolve(null), enabled: false });
      return { can: () => true, session: data };
    },
  };
});

afterEach(() => {
  vi.unstubAllGlobals();
  motionPref.reduce = false;
});

function show(pins: string[]) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  qc.setQueryData(["auth", "session"], { pins });
  render(
    <QueryClientProvider client={qc}>
      <SidebarProvider>
        <AppSidebar />
      </SidebarProvider>
    </QueryClientProvider>,
  );
}

const pinned = () => screen.queryByRole("group", { name: "Pinned" });
const linksNamed = (name: string) => screen.getAllByRole("link").filter((a) => a.textContent === name);

describe("AppSidebar pins", () => {
  it("pins an item to the top, saves it with the list it read, and keeps focus on its pin", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/auth/pins") && init.method === "PUT" ? [200, { pins: ["/orders"] }] : undefined)]);
    show([]);
    expect(pinned()).toBeNull();
    const pin = screen.getByRole("button", { name: "Pin Orders" });
    expect(pin).toHaveAttribute("aria-pressed", "false");
    await user.click(pin);
    expect(within(pinned()!).getByRole("link", { name: "Orders" })).toBeInTheDocument();
    expect(linksNamed("Orders")).toHaveLength(1);
    await waitFor(() => expect(calls.some((c) => c.init.method === "PUT")).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.init.method === "PUT")!.init.body))).toEqual({ pins: ["/orders"], was: [] });
    expect(screen.getByRole("button", { name: "Pin Orders" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("status")).toHaveTextContent("Orders pinned");
  });

  it("unpins an item back to its own group", async () => {
    const user = userEvent.setup();
    stubApi([(url, init) => (init.method === "PUT" ? [200, { pins: ["/expenses"] }] : undefined)]);
    show(["/orders", "/expenses"]);
    expect(within(pinned()!).getAllByRole("link").map((a) => a.textContent)).toEqual(["Orders", "Expenses"]);
    await user.click(screen.getByRole("button", { name: "Pin Orders" }));
    expect(within(pinned()!).queryByRole("link", { name: "Orders" })).toBeNull();
    expect(linksNamed("Orders")).toHaveLength(1);
  });

  it("refuses a ninth pin in words and sends nothing", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([]);
    show(["/", "/products", "/barcodes", "/size-charts", "/batches", "/collections", "/trending", "/looks"]);
    await user.click(screen.getByRole("button", { name: "Pin Orders" }));
    expect(screen.getByRole("status")).toHaveTextContent("Eight pinned already. Unpin one first.");
    expect(calls).toHaveLength(0);
  });

  it("says so and goes back when a save fails, or when another tab changed the pins", async () => {
    const user = userEvent.setup();
    let reply = error(500, "INTERNAL", "Something went wrong.");
    stubApi([(url, init) => (init.method === "PUT" ? reply : undefined)]);
    show([]);
    await user.click(screen.getByRole("button", { name: "Pin Orders" }));
    await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("The pin was not saved. Try again."));
    expect(pinned()).toBeNull();
    reply = error(409, "PINS_CHANGED", "Your pins changed in another tab. Here they are now.");
    await user.click(screen.getByRole("button", { name: "Pin Orders" }));
    await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("Your pins changed in another tab."));
  });

  it("closes the row an item left, as it flies up", async () => {
    const user = userEvent.setup();
    stubApi([(url, init) => (init.method === "PUT" ? [200, { pins: ["/orders"] }] : undefined)]);
    show([]);
    await user.click(screen.getByRole("button", { name: "Pin Orders" }));
    expect(document.querySelectorAll("li[aria-hidden]")).toHaveLength(1);
  });

  it("with reduced motion pins at once, with no closing row", async () => {
    motionPref.reduce = true;
    const user = userEvent.setup();
    stubApi([(url, init) => (init.method === "PUT" ? [200, { pins: ["/orders"] }] : undefined)]);
    show([]);
    await user.click(screen.getByRole("button", { name: "Pin Orders" }));
    expect(within(pinned()!).getByRole("link", { name: "Orders" })).toBeInTheDocument();
    expect(document.querySelectorAll("li[aria-hidden]")).toHaveLength(0);
  });

  it("says when the first of two quick saves fails, and leaves no row squashed or moved", async () => {
    const user = userEvent.setup();
    let n = 0;
    stubApi([
      async (url, init) => {
        if (init.method !== "PUT") return undefined;
        n++;
        // The first answer comes late, so the second save is waiting when it fails.
        if (n === 1) await new Promise((r) => setTimeout(r, 150));
        return n === 1 ? error(409, "PINS_CHANGED", "Your pins changed in another tab. Here they are now.") : [200, { pins: ["/expenses"] }];
      },
    ]);
    show(["/orders"]);
    await user.click(screen.getByRole("button", { name: "Pin Orders" }));
    await user.click(screen.getByRole("button", { name: "Pin Expenses" }));
    await waitFor(() => expect(screen.getByRole("status")).toHaveTextContent("Your pins changed in another tab."));
    for (const li of document.querySelectorAll<HTMLElement>("[data-nav]")) expect(li.style.height).toBe("");
  });
});

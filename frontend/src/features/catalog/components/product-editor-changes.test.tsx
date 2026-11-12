import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { product, sessionFor } from "../test/fixtures";
import { ProductEditorBody } from "./product-editor-body";

vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor("catalog.view", "catalog.manage") }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/products/p1", useSearchParams: () => new URLSearchParams() }));

type Call = [string, RequestInit | undefined];
const callsTo = (m: ReturnType<typeof vi.fn>, part: string) => (m.mock.calls as unknown as Call[]).filter((c) => String(c[0]).includes(part));

const client = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
const tree = (p = product()) => (
  <QueryClientProvider client={client}>
    <ProductEditorBody product={p} />
  </QueryClientProvider>
);

beforeEach(() => client.clear());
afterEach(() => vi.unstubAllGlobals());

describe("product editor, changes underneath", () => {
  it("keeps what was typed and the loaded version when another person changes the product, and says so", async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn(() => Promise.resolve(new Response(JSON.stringify(product({ name: "Mine", version: 5 })), { status: 200 })));
    vi.stubGlobal("fetch", fetchMock);
    const { rerender } = render(tree());
    await user.type(screen.getByLabelText("Name"), " II");
    rerender(tree(product({ name: "Theirs", version: 4 })));
    expect(screen.getByText("Someone else changed this product. Reload to see their changes.")).toBeInTheDocument();
    expect(screen.getByLabelText("Name")).toHaveValue("Classic felt hat II");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(callsTo(fetchMock, "/v1/products/p1").filter((c) => c[1]?.method === "PATCH")).toHaveLength(1));
    const patch = callsTo(fetchMock, "/v1/products/p1").find((c) => c[1]?.method === "PATCH");
    expect(JSON.parse(String(patch?.[1]?.body)).version).toBe(3);
  });

  it("shows a newer version quietly when nothing was typed", () => {
    const { rerender } = render(tree());
    rerender(tree(product({ name: "Theirs", version: 4 })));
    expect(screen.getByLabelText("Name")).toHaveValue("Theirs");
    expect(screen.queryByText(/Someone else changed this product/)).not.toBeInTheDocument();
  });

  it("asks before making a copy while there are unsaved changes", async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn(() => Promise.resolve(new Response(JSON.stringify(product({ id: "p2" })), { status: 201 })));
    vi.stubGlobal("fetch", fetchMock);
    render(tree());
    await user.type(screen.getByLabelText("Name"), " II");
    await user.click(screen.getByRole("button", { name: "More actions" }));
    await user.click(await screen.findByRole("menuitem", { name: "Duplicate" }));
    expect(await screen.findByText("Make a copy?")).toBeInTheDocument();
    expect(callsTo(fetchMock, "/duplicate")).toHaveLength(0);
    await user.click(screen.getByRole("button", { name: "Make copy" }));
    await waitFor(() => expect(callsTo(fetchMock, "/duplicate")).toHaveLength(1));
  });

  it("copies at once when nothing is unsaved", async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn(() => Promise.resolve(new Response(JSON.stringify(product({ id: "p2" })), { status: 201 })));
    vi.stubGlobal("fetch", fetchMock);
    render(tree());
    await user.click(screen.getByRole("button", { name: "More actions" }));
    await user.click(await screen.findByRole("menuitem", { name: "Duplicate" }));
    await waitFor(() => expect(callsTo(fetchMock, "/duplicate")).toHaveLength(1));
    expect(screen.queryByText("Make a copy?")).not.toBeInTheDocument();
  });

  it("shows the different rate fields again when Discard brings the saved values back", async () => {
    const user = userEvent.setup();
    render(tree(product({ gst_rate_percent: 5, gst_over_rate_percent: 18, gst_band_limit_paise: 100000 })));
    expect(screen.getByLabelText("Price limit per piece")).toBeInTheDocument();
    await user.click(screen.getByRole("checkbox", { name: "Different rate above a price per piece" }));
    expect(screen.queryByLabelText("Price limit per piece")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Discard" }));
    expect(screen.getByLabelText("Price limit per piece")).toBeInTheDocument();
  });
});

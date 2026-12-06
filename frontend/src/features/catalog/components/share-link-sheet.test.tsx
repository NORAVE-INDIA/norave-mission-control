import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import type { ShareLink } from "../api/share-links";
import { ShareLinkSheet } from "./share-link-sheet";

afterEach(() => vi.unstubAllGlobals());

const KEY = "AbCdEfGhIjKlMnOpQrStUvWxYz012345";
const saved: ShareLink = {
  id: "s1", name: "Buyer Asha", kind: "lookbook", collection_id: null, collection_name: "", key: KEY, gate: true, ends_at: null,
  active: true, live: true, version: 1, updated_by_name: "QA Owner", updated_at: "2026-12-07T00:00:00Z",
};

function show(ui: React.ReactNode) {
  const api = stubApi([(url, init) => (url.includes("/v1/share-links") && init.method && init.method !== "GET" ? [201, saved] : undefined)]);
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>{ui}</QueryClientProvider>);
  return api;
}

describe("a share link", () => {
  it("makes a lookbook link with the email gate on, then shows its address to copy", async () => {
    const user = userEvent.setup();
    const { calls } = show(<ShareLinkSheet link={null} editable onOpenChange={vi.fn()} />);
    await user.type(screen.getByLabelText("Name"), "Buyer Asha");
    await user.click(screen.getByRole("button", { name: "Make link" }));
    const sent = calls.find((c) => c.init.method === "POST");
    expect(JSON.parse(String(sent?.init.body))).toMatchObject({ name: "Buyer Asha", kind: "lookbook", gate: true, ends_at: null, version: 0 });
    expect(await screen.findByText(new RegExp(`/s/${KEY}$`))).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Copy link/ })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Switch off/ })).toBeInTheDocument();
  });

  it("tells a role that cannot share why, with nothing to change", () => {
    show(<ShareLinkSheet link={saved} editable={false} onOpenChange={vi.fn()} />);
    expect(screen.getByText("Only owners, admins and editors share links.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Save link|Switch off/ })).not.toBeInTheDocument();
    expect(screen.getByLabelText("Name")).toBeDisabled();
  });
});

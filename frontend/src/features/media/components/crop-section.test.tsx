import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { MediaAsset } from "../api/schemas";
import { CropSection } from "./crop-section";

const asset: MediaAsset = {
  id: "a".repeat(32),
  alt_text: "A hat",
  original_filename: "hat.jpg",
  width: 1000,
  height: 800,
  created_at: "2026-11-12T10:00:00Z",
  usage_count: 0,
  status: "ready",
  crops: {},
  variants: [{ ratio: "orig", width: 960, height: 768, url: "https://cdn.test/hat.webp" }],
  usages: [],
};

function show() {
  const qc = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <CropSection asset={asset} />
    </QueryClientProvider>,
  );
}

afterEach(() => vi.unstubAllGlobals());

describe("CropSection", () => {
  it("marks an unsaved crop in words for screen readers and hides the dot", async () => {
    show();
    const tab = screen.getByRole("tab", { name: "Square" });
    expect(tab).toHaveAccessibleName("Square");
    fireEvent.keyDown(screen.getByRole("group", { name: "Square crop frame" }), { key: "ArrowRight" });
    await waitFor(() => expect(screen.getByRole("tab", { name: /^Square\s*\(unsaved changes\)$/ })).toBeInTheDocument());
    const dot = screen.getByRole("tab", { name: /^Square\s*\(unsaved changes\)$/ }).querySelector("[aria-hidden]");
    expect(dot).not.toBeNull();
  });

  it("shows the too small crop sentence inline", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(() => Promise.resolve(new Response(JSON.stringify({ error: { code: "CROP_TOO_SMALL", message: "Some other server wording." } }), { status: 422 }))),
    );
    const user = userEvent.setup();
    show();
    fireEvent.keyDown(screen.getByRole("group", { name: "Square crop frame" }), { key: "ArrowRight" });
    await user.click(screen.getByRole("button", { name: "Save crops" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("The crop is too small. Make it larger and save again.");
  });
});

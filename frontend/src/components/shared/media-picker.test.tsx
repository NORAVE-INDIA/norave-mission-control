import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { MediaPicker } from "./media-picker";

const item = (id: string, alt: string) => ({ id, alt_text: alt, original_filename: `${alt}.jpg`, created_at: "2026-11-01T10:00:00Z", thumb_url: null, usage_count: 0 });
const ITEMS = [item("a", "Front of the hat"), item("b", "Side of the hat"), item("c", "Brim of the hat")];

afterEach(() => vi.unstubAllGlobals());

function show(props: Partial<React.ComponentProps<typeof MediaPicker>> = {}) {
  vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response(JSON.stringify({ items: ITEMS, total: 3, page: 1, size: 24 }), { status: 200 }))));
  const onPick = vi.fn();
  const onOpenChange = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MediaPicker open onOpenChange={onOpenChange} title="Add images" onPick={onPick} {...props} />
    </QueryClientProvider>,
  );
  return { onPick, onOpenChange };
}

describe("MediaPicker", () => {
  it("lists the library and hands back picked ids in the order picked", async () => {
    const user = userEvent.setup();
    const { onPick, onOpenChange } = show({ multiple: true, max: 3 });
    await user.click(await screen.findByRole("button", { name: /Brim of the hat/ }));
    await user.click(screen.getByRole("button", { name: /Front of the hat/ }));
    expect(screen.getByText("2 of 3 picked")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Add images" }));
    expect(onPick).toHaveBeenCalledWith(["c", "a"], "Brim of the hat");
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("stops at the most that can be picked", async () => {
    const user = userEvent.setup();
    show({ multiple: true, max: 2 });
    await user.click(await screen.findByRole("button", { name: /Front of the hat/ }));
    await user.click(screen.getByRole("button", { name: /Side of the hat/ }));
    expect(screen.getByRole("button", { name: /Brim of the hat/ })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: /Side of the hat/ }));
    expect(screen.getByRole("button", { name: /Brim of the hat/ })).toBeEnabled();
  });

  it("single mode replaces the pick, and an image already in use cannot be picked again", async () => {
    const user = userEvent.setup();
    const { onPick } = show({ exclude: ["b"], confirmLabel: "Use as cover" });
    await user.click(await screen.findByRole("button", { name: /Front of the hat/ }));
    await user.click(screen.getByRole("button", { name: /Brim of the hat/ }));
    expect(screen.getByRole("button", { name: /Side of the hat/ })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Use as cover" }));
    expect(onPick).toHaveBeenCalledWith(["c"], "Brim of the hat");
  });

  it("has Upload new and starts with nothing picked, so the button is off", async () => {
    show({ multiple: true });
    expect(await screen.findByRole("button", { name: "Upload new" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Add images" })).toBeDisabled();
  });
});

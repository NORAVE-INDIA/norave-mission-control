import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { VaultItem } from "../api/schemas";
import { VaultFormDialog } from "./vault-form-dialog";

const saved = (over: Partial<VaultItem> = {}): VaultItem => ({ id: "v1", name: "Shiprocket login", category: "Logistics", has_notes: true, updated_at: "2026-11-12T10:00:00Z", ...over });

function setup(item: VaultItem) {
  const fetchMock = vi.fn(() => Promise.resolve(new Response(JSON.stringify(item), { status: 200 })));
  vi.stubGlobal("fetch", fetchMock);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
      <VaultFormDialog item={item} categories={[]} onClose={() => undefined} onSaved={() => undefined} />
    </QueryClientProvider>,
  );
  return fetchMock;
}

const sentBody = (m: ReturnType<typeof vi.fn>) => JSON.parse((m.mock.calls[0] as unknown as [string, RequestInit])[1].body as string);

afterEach(() => vi.unstubAllGlobals());

describe("VaultFormDialog remove notes", () => {
  it("offers Remove saved notes only when notes are saved", () => {
    setup(saved({ has_notes: false }));
    expect(screen.queryByLabelText("Remove saved notes")).not.toBeInTheDocument();
  });

  it("ticking it disables the notes field and sends notes: null", async () => {
    const fetchMock = setup(saved());
    const user = userEvent.setup();
    await user.click(screen.getByLabelText("Remove saved notes"));
    expect(screen.getByLabelText("Notes (optional)")).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    expect(sentBody(fetchMock)).toEqual({ notes: null });
  });

  it("an empty notes field sends nothing about notes", async () => {
    const fetchMock = setup(saved());
    const user = userEvent.setup();
    await user.clear(screen.getByLabelText("Name"));
    await user.type(screen.getByLabelText("Name"), "Renamed");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    expect(sentBody(fetchMock)).toEqual({ name: "Renamed" });
  });
});

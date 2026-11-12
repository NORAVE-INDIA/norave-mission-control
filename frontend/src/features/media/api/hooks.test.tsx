import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { apiGet } from "@/lib/api/client";

import { DEFAULT_FILTERS, type MediaFilters } from "../lib/filters";
import { keepWithinView, useMediaList } from "./hooks";

vi.mock("@/lib/api/client", async (importOriginal) => ({ ...(await importOriginal<typeof import("@/lib/api/client")>()), apiGet: vi.fn() }));

const page = (name: string) => ({
  items: [{ id: name, alt_text: name, original_filename: `${name}.jpg`, created_at: "2026-11-12T10:00:00Z", usage_count: 0 }],
  total: 1,
  page: 1,
  size: 24,
});

beforeEach(() => {
  vi.mocked(apiGet).mockReset();
});

describe("keepWithinView", () => {
  it("keeps data only for the same view", () => {
    const before = { queryKey: ["media", "list", { view: "library" }] as const };
    const data = page("a");
    expect(keepWithinView("library", data, before)).toBe(data);
    expect(keepWithinView("trash", data, before)).toBeUndefined();
    expect(keepWithinView("library", undefined, undefined)).toBeUndefined();
  });
});

describe("useMediaList", () => {
  it("keeps the old page while paging, but shows the skeleton when the tab changes", async () => {
    let release: (v: ReturnType<typeof page>) => void = () => {};
    vi.mocked(apiGet).mockImplementation(((path: string) => {
      if (path.includes("view=trash")) return new Promise<ReturnType<typeof page>>((r) => (release = r));
      return Promise.resolve(page(path.includes("page=2") ? "second" : "first"));
    }) as typeof apiGet);
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>;
    const { result, rerender } = renderHook(({ f }: { f: MediaFilters }) => useMediaList(f, true), { wrapper, initialProps: { f: DEFAULT_FILTERS } });
    await waitFor(() => expect(result.current.data?.items[0].id).toBe("first"));

    // Same tab, next page: the old page is shown while it loads.
    rerender({ f: { ...DEFAULT_FILTERS, page: 2 } });
    await waitFor(() => expect(result.current.data?.items[0].id).toBe("second"));

    // Other tab: nothing from the library is shown while the trash loads.
    rerender({ f: { ...DEFAULT_FILTERS, view: "trash" } });
    expect(result.current.isPending).toBe(true);
    expect(result.current.data).toBeUndefined();
    release(page("trashed"));
    await waitFor(() => expect(result.current.data?.items[0].id).toBe("trashed"));
  });
});

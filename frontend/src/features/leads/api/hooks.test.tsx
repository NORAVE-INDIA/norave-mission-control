import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { useDownloadLeads } from "./hooks";

function wrapper({ children }: { children: React.ReactNode }) {
  return <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>{children}</QueryClientProvider>;
}

afterEach(() => vi.unstubAllGlobals());

describe("useDownloadLeads", () => {
  it("fetches the leads file through sign in, never as a plain link", async () => {
    const created = vi.fn(() => "blob:leads");
    vi.stubGlobal("URL", Object.assign(URL, { createObjectURL: created, revokeObjectURL: vi.fn() }));
    const { calls } = stubApi([(url) => (url.endsWith("/v1/leads/export?format=pdf") ? [200, "Kind,Name"] : undefined)]);
    const { result } = renderHook(() => useDownloadLeads(), { wrapper });
    await act(() => result.current.mutateAsync("pdf"));
    expect(calls[0].init.credentials).toBe("include");
    expect(created).toHaveBeenCalledOnce();
  });

  it("shows the server's plain answer when the download is refused", async () => {
    stubApi([(url) => (url.endsWith("/v1/leads/export?format=pdf") ? error(500, "INTERNAL", "Something went wrong on our side. Please try again.") : undefined)]);
    const { result } = renderHook(() => useDownloadLeads(), { wrapper });
    act(() => result.current.mutate("pdf"));
    await waitFor(() => expect(result.current.error?.message).toBe("Something went wrong on our side. Please try again."));
  });
});

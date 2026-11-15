import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/lib/api/client";
import { error, stubApi } from "@/test/api-mock";

import { previewMessage, usePreviewLink } from "./preview";

function wrapper({ children }: { children: React.ReactNode }) {
  return <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>{children}</QueryClientProvider>;
}

afterEach(() => vi.unstubAllGlobals());

describe("usePreviewLink", () => {
  it("posts to the preview link address and returns the link", async () => {
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/preview-link") && init.method === "POST" ? [200, { url: "https://store.test/preview?t=abc", expires_at: "2026-11-14T10:15:00Z" }] : undefined)]);
    const { result } = renderHook(() => usePreviewLink(), { wrapper });
    let out: { url: string } | undefined;
    await act(async () => {
      out = await result.current.mutateAsync();
    });
    expect(out?.url).toBe("https://store.test/preview?t=abc");
    expect(calls).toHaveLength(1);
  });
  it("fails with the server's error", async () => {
    stubApi([() => error(409, "NOTHING_TO_PREVIEW", "There is no draft to preview. Make a change first.")]);
    const { result } = renderHook(() => usePreviewLink(), { wrapper });
    await act(async () => {
      await expect(result.current.mutateAsync()).rejects.toBeInstanceOf(ApiError);
    });
  });
});

describe("previewMessage", () => {
  const api = (status: number, code: string) => new ApiError(status, code, "server words");
  it("says each refusal in plain words", () => {
    expect(previewMessage(api(409, "NOTHING_TO_PREVIEW"))).toMatch(/nothing to preview/i);
    expect(previewMessage(api(503, "PREVIEW_NOT_SET_UP"))).toMatch(/not set up/i);
    expect(previewMessage(api(429, "RATE_LIMITED"))).toMatch(/too many/i);
    expect(previewMessage(api(403, "FORBIDDEN"))).toMatch(/not allowed/i);
  });
  it("uses a general line for anything else", () => {
    expect(previewMessage(new Error("boom"))).toBe("The preview could not be opened. Please try again.");
    expect(previewMessage(api(500, "INTERNAL"))).toBe("The preview could not be opened. Please try again.");
  });
});

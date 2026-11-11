import { afterEach, describe, expect, it, vi } from "vitest";

afterEach(() => {
  vi.unstubAllEnvs();
  vi.resetModules();
});

async function load(apiUrl?: string) {
  if (apiUrl !== undefined) vi.stubEnv("NEXT_PUBLIC_API_URL", apiUrl);
  return import("./client");
}

describe("apiUrl", () => {
  it("uses the local API by default", async () => {
    const { apiUrl } = await load();
    expect(apiUrl("/healthz")).toBe("http://localhost:8200/healthz");
  });

  it("uses this page's own address for same-origin", async () => {
    const { apiUrl } = await load("same-origin");
    expect(apiUrl("/v1/system")).toBe(`${window.location.origin}/v1/system`);
  });

  it("uses a full address when given one", async () => {
    const { apiUrl } = await load("https://api.example.com");
    expect(apiUrl("/healthz")).toBe("https://api.example.com/healthz");
  });
});

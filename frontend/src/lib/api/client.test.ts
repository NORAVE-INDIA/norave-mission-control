import { afterEach, describe, expect, it, vi } from "vitest";
import { z } from "zod";

afterEach(() => {
  vi.unstubAllEnvs();
  vi.resetModules();
});

async function load(apiUrl?: string) {
  if (apiUrl !== undefined) vi.stubEnv("NEXT_PUBLIC_API_URL", apiUrl);
  return import("./client");
}

describe("apiUrl", () => {
  it("uses this page's own address by default", async () => {
    const { apiUrl } = await load();
    expect(apiUrl("/health")).toBe(`${window.location.origin}/health`);
  });

  it("uses this page's own address for same-origin", async () => {
    const { apiUrl } = await load("same-origin");
    expect(apiUrl("/v1/system")).toBe(`${window.location.origin}/v1/system`);
  });

  it("uses a full address when given one", async () => {
    const { apiUrl } = await load("https://api.example.com");
    expect(apiUrl("/health")).toBe("https://api.example.com/health");
  });
});

function reply(status: number, body: unknown) {
  return Promise.resolve(new Response(body === null ? null : JSON.stringify(body), { status, headers: { "content-type": "application/json" } }));
}
const errBody = (code: string, message = "Nope") => ({ error: { code, message } });

describe("apiSend", () => {
  it("sends the CSRF token and JSON on a change", async () => {
    const { apiSend, setCsrfToken } = await load("same-origin");
    setCsrfToken("tok123");
    const fetchMock = vi.fn(() => reply(200, { ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    await apiSend("POST", "/v1/team/invites", { email: "a@b.co" }, z.object({ ok: z.boolean() }));
    const init = (fetchMock.mock.calls[0] as unknown as [string, RequestInit])[1];
    const headers = init.headers as Record<string, string>;
    expect(headers["X-CSRF-Token"]).toBe("tok123");
    expect(headers["Content-Type"]).toBe("application/json");
    expect(init.credentials).toBe("include");
    expect(init.method).toBe("POST");
    vi.unstubAllGlobals();
  });

  it("sends a file upload as it is, with the token and no JSON type", async () => {
    const { apiSend, setCsrfToken } = await load("same-origin");
    setCsrfToken("tok123");
    const fetchMock = vi.fn(() => reply(201, { ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    const form = new FormData();
    form.append("file", new Blob(["seller-sku\tprice\n"]), "report.txt");
    await apiSend("POST", "/v1/amazon/checks/report", form, z.object({ ok: z.boolean() }));
    const init = (fetchMock.mock.calls[0] as unknown as [string, RequestInit])[1];
    const headers = init.headers as Record<string, string>;
    expect(init.body).toBe(form);
    expect(headers["Content-Type"]).toBeUndefined();
    expect(headers["X-CSRF-Token"]).toBe("tok123");
    vi.unstubAllGlobals();
  });

  it("does not send a token on reads", async () => {
    const { apiGet, setCsrfToken } = await load("same-origin");
    setCsrfToken("tok123");
    const fetchMock = vi.fn(() => reply(200, { ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    await apiGet("/v1/team", z.object({ ok: z.boolean() }));
    const headers = (fetchMock.mock.calls[0] as unknown as [string, RequestInit])[1].headers as Record<string, string>;
    expect(headers["X-CSRF-Token"]).toBeUndefined();
    vi.unstubAllGlobals();
  });

  it("sends a signed out person to sign in", async () => {
    const { apiGet, setUnauthenticatedHandler } = await load("same-origin");
    const go = vi.fn();
    setUnauthenticatedHandler(go);
    vi.stubGlobal("fetch", vi.fn(() => reply(401, errBody("UNAUTHENTICATED", "Please sign in."))));
    await expect(apiGet("/v1/team", z.unknown())).rejects.toMatchObject({ status: 401, code: "UNAUTHENTICATED" });
    expect(go).toHaveBeenCalledOnce();
    vi.unstubAllGlobals();
  });

  it("does not redirect on a wrong code, and does not redirect when told not to", async () => {
    const { apiSend, apiGet, setUnauthenticatedHandler } = await load("same-origin");
    const go = vi.fn();
    setUnauthenticatedHandler(go);
    vi.stubGlobal("fetch", vi.fn(() => reply(401, errBody("INVALID_CODE"))));
    await expect(apiSend("POST", "/v1/auth/login/2fa", { code: "1" }, z.unknown())).rejects.toMatchObject({ code: "INVALID_CODE" });
    vi.stubGlobal("fetch", vi.fn(() => reply(401, errBody("UNAUTHENTICATED"))));
    await expect(apiGet("/v1/auth/session", z.unknown(), undefined, { redirectOn401: false })).rejects.toBeTruthy();
    expect(go).not.toHaveBeenCalled();
    vi.unstubAllGlobals();
  });

  it("asks for a fresh code on step up required and retries once", async () => {
    const { apiSend, setStepUpHandler } = await load("same-origin");
    const handler = vi.fn(() => Promise.resolve(true));
    setStepUpHandler(handler);
    const fetchMock = vi
      .fn()
      .mockImplementationOnce(() => reply(403, errBody("STEP_UP_REQUIRED")))
      .mockImplementationOnce(() => reply(200, { ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    const out = await apiSend("PATCH", "/v1/team/1", { role: "admin" }, z.object({ ok: z.boolean() }));
    expect(out).toEqual({ ok: true });
    expect(handler).toHaveBeenCalledOnce();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    vi.unstubAllGlobals();
  });

  it("gives up when the step up is cancelled, and never loops", async () => {
    const { apiSend, setStepUpHandler } = await load("same-origin");
    setStepUpHandler(() => Promise.resolve(false));
    const fetchMock = vi.fn(() => reply(403, errBody("STEP_UP_REQUIRED")));
    vi.stubGlobal("fetch", fetchMock);
    await expect(apiSend("PATCH", "/v1/team/1", {}, z.unknown())).rejects.toMatchObject({ code: "STEP_UP_REQUIRED" });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    vi.unstubAllGlobals();
  });

  it("accepts a 204 with the no content schema and keeps field errors", async () => {
    const { apiSend, noContent } = await load("same-origin");
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response(null, { status: 204 }))));
    await expect(apiSend("POST", "/v1/auth/logout", undefined, noContent)).resolves.toBeNull();
    vi.stubGlobal("fetch", vi.fn(() => reply(400, { error: { code: "VALIDATION", message: "Bad", fields: { password: "Too short" } } })));
    await expect(apiSend("POST", "/x", {}, z.unknown())).rejects.toMatchObject({ fields: { password: "Too short" } });
    vi.unstubAllGlobals();
  });
});

describe("apiDownload", () => {
  it("returns the file and the name the server suggested", async () => {
    const { apiDownload } = await load("same-origin");
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response("a,b", { status: 200, headers: { "Content-Disposition": 'attachment; filename="norave-ranch-hat-list-2026-11-15.csv"' } }))));
    const out = await apiDownload("/v1/lists/product/p1/export");
    expect(out.fileName).toBe("norave-ranch-hat-list-2026-11-15.csv");
    expect(await out.blob.text()).toBe("a,b");
    vi.unstubAllGlobals();
  });

  it("asks for a fresh code, then tries once more, and says why when it is refused", async () => {
    const { apiDownload, setStepUpHandler } = await load("same-origin");
    const handler = vi.fn(() => Promise.resolve(true));
    setStepUpHandler(handler);
    const fetchMock = vi.fn().mockImplementationOnce(() => reply(403, errBody("STEP_UP_REQUIRED"))).mockImplementationOnce(() => Promise.resolve(new Response("x", { status: 200 })));
    vi.stubGlobal("fetch", fetchMock);
    await expect(apiDownload("/v1/lists/product/p1/export")).resolves.toMatchObject({ fileName: "download" });
    expect(handler).toHaveBeenCalledOnce();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    vi.stubGlobal("fetch", vi.fn(() => reply(403, errBody("FORBIDDEN"))));
    await expect(apiDownload("/v1/lists/product/p1/export")).rejects.toMatchObject({ code: "FORBIDDEN" });
    vi.unstubAllGlobals();
  });
});

describe("safeNext", () => {
  it("only allows paths inside this site", async () => {
    const { safeNext, loginUrl } = await load("same-origin");
    expect(safeNext("/team?x=1")).toBe("/team?x=1");
    expect(safeNext("https://evil.test")).toBe("/");
    expect(safeNext("//evil.test")).toBe("/");
    expect(safeNext(null)).toBe("/");
    expect(safeNext("/\t/evil.test")).toBe("/");
    expect(loginUrl("/audit")).toBe("/login?next=%2Faudit");
    expect(loginUrl("/")).toBe("/login");
  });
});

describe("NOT_READY lists", () => {
  it("keeps fields.items for the publish dialog and fields that are sentences for the form", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ error: { code: "NOT_READY", message: "Not ready.", fields: { items: [{ code: "NO_HSN" }], name: "Too short." } } }), { status: 422 })));
    const { apiGet, ApiError } = await load();
    const err = await apiGet("/v1/x", z.unknown()).catch((e: unknown) => e);
    vi.unstubAllGlobals();
    expect(err).toBeInstanceOf(ApiError);
    expect((err as InstanceType<typeof ApiError>).items).toEqual([{ code: "NO_HSN" }]);
    expect((err as InstanceType<typeof ApiError>).fields).toEqual({ name: "Too short." });
  });
});

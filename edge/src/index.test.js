import assert from "node:assert/strict";
import { afterEach, beforeEach, describe, it } from "node:test";

import worker, { CLIENT_IP_HEADER, LIVE_GATE_HEADER, ORIGIN_HEADER, isApiPath } from "./index.js";

const env = {
  ORIGIN_SECRET: "s".repeat(40),
  API_ORIGIN: "https://api-123.a.run.app",
  WEB_ORIGIN: "https://web-123.a.run.app",
};

let calls;
const realFetch = globalThis.fetch;
beforeEach(() => {
  calls = [];
  globalThis.fetch = async (url, init) => {
    calls.push({ url: String(url), init });
    return new Response("ok", { status: 200 });
  };
});
afterEach(() => {
  globalThis.fetch = realFetch;
});

describe("isApiPath", () => {
  for (const [path, want] of [
    ["/v1", true],
    ["/v1/site", true],
    ["/health", true],
    ["/ready", true],
    ["/", false],
    ["/v1x", false],
    ["/api/warm", false],
    ["/healthy", false],
    ["/mcp", true],
    ["/oauth/token", true],
    ["/.well-known/oauth-authorization-server", true],
    ["/.well-known/oauth-protected-resource/mcp", true],
    ["/mcpx", false],
    ["/connect", false],
    ["/.well-known/security.txt", false],
  ]) {
    it(`${path} -> ${want}`, () => assert.equal(isApiPath(path), want));
  }
});

describe("fetch", () => {
  it("sends API paths to the API with the secret and the visitor's address", async () => {
    const req = new Request("https://edge.example/v1/site?x=1", {
      headers: { "cf-connecting-ip": "1.2.3.4", [ORIGIN_HEADER]: "forged", [CLIENT_IP_HEADER]: "9.9.9.9" },
    });
    await worker.fetch(req, env);
    assert.equal(calls[0].url, "https://api-123.a.run.app/v1/site?x=1");
    const h = calls[0].init.headers;
    assert.equal(h.get(ORIGIN_HEADER), env.ORIGIN_SECRET);
    assert.equal(h.get(CLIENT_IP_HEADER), "1.2.3.4");
    assert.equal(h.get("x-forwarded-host"), "edge.example");
  });

  it("sends pages to the website", async () => {
    await worker.fetch(new Request("https://edge.example/api/warm"), env);
    assert.equal(calls[0].url, "https://web-123.a.run.app/api/warm");
  });

  it("passes a POST body through", async () => {
    await worker.fetch(new Request("https://edge.example/v1/x", { method: "POST", body: "{}" }), env);
    assert.equal(calls[0].init.method, "POST");
    assert.ok(calls[0].init.body);
  });

  it("rewrites redirects that point at run.app", async () => {
    globalThis.fetch = async () => new Response(null, { status: 307, headers: { location: "https://web-123.a.run.app/next?a=1" } });
    const res = await worker.fetch(new Request("https://edge.example/old"), env);
    assert.equal(res.headers.get("location"), "https://edge.example/next?a=1");
  });

  it("answers 503 until it is configured", async () => {
    const res = await worker.fetch(new Request("https://edge.example/"), {});
    assert.equal(res.status, 503);
    assert.equal(calls.length, 0);
  });
});

describe("live updates", () => {
  const gate = "g".repeat(48);
  const joins = [];
  const live = { fetch: async (req) => { joins.push(req); return new Response("joined", { status: 200 }); } };
  const liveEnv = { ...env, LIVE: live, LIVE_GATE: gate };
  const upgrade = (cookie, sent = {}) =>
    new Request("https://mc.example/live", { headers: { upgrade: "websocket", cookie, [LIVE_GATE_HEADER]: "from-the-visitor", ...sent } });

  it("joins a signed in tab to the Mission Control room with the gate secret, never the visitor's", async () => {
    joins.length = 0;
    const res = await worker.fetch(upgrade("mc_session=abc"), liveEnv);
    assert.equal(res.status, 200);
    assert.equal(calls[0].url, "https://api-123.a.run.app/v1/auth/session");
    assert.equal(new Headers(calls[0].init.headers).get("cookie"), "mc_session=abc");
    assert.equal(joins.length, 1);
    assert.equal(joins[0].url, "https://live/connect?room=mc");
    assert.equal(joins[0].headers.get(LIVE_GATE_HEADER), gate);
    assert.equal(joins[0].headers.get("cookie"), null);
  });

  it("refuses a tab that is not signed in, and is quiet when live updates are not set up", async () => {
    joins.length = 0;
    globalThis.fetch = async () => new Response("no", { status: 401 });
    assert.equal((await worker.fetch(upgrade(""), liveEnv)).status, 401);
    assert.equal(joins.length, 0);
    assert.equal((await worker.fetch(upgrade("mc_session=abc"), env)).status, 404);
    globalThis.fetch = async () => {
      throw new TypeError("network down");
    };
    assert.equal((await worker.fetch(upgrade("mc_session=abc"), liveEnv)).status, 503);
  });
});


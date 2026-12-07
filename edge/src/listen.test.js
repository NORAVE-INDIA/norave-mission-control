import assert from "node:assert/strict";
import { afterEach, beforeEach, describe, it } from "node:test";

import { isListen, listen, sse } from "./listen.js";

const realFetch = globalThis.fetch;
let check;
beforeEach(() => {
  check = { status: 200, body: { stale: false, expires_in: 3600 } };
  globalThis.fetch = async () =>
    new Response(JSON.stringify(check.body), { status: check.status, headers: { "www-authenticate": 'Bearer resource_metadata="x"' } });
});
afterEach(() => {
  globalThis.fetch = realFetch;
});

/** A live room socket the test drives by hand. */
function room() {
  const handlers = {};
  return {
    socket: { accept() {}, close() { this.closed = true; }, addEventListener: (t, fn) => (handlers[t] = fn) },
    say: (note) => handlers.message?.({ data: JSON.stringify(note) }),
  };
}

const listenRequest = (body = { jsonrpc: "2.0", id: 7, method: "subscriptions/listen", params: { notifications: { toolsListChanged: true } } }) =>
  new Request("https://mc.example/mcp", { method: "POST", headers: { "mcp-method": "subscriptions/listen", authorization: "Bearer t" }, body: JSON.stringify(body) });

async function events(res, n) {
  const reader = res.body.getReader();
  const dec = new TextDecoder();
  let text = "";
  while ((text.match(/^data: /gm) ?? []).length < n) {
    const { value, done } = await reader.read();
    if (done) break;
    text += dec.decode(value);
  }
  reader.releaseLock();
  return [...text.matchAll(/^data: (.*)$/gm)].map((m) => JSON.parse(m[1]));
}

describe("MCP update streams", () => {
  it("knows an app's update stream", () => {
    assert.ok(isListen(listenRequest()));
    assert.ok(!isListen(new Request("https://mc.example/mcp", { method: "POST", headers: { "mcp-method": "tools/list" } })));
    assert.equal(sse({ a: 1 }), 'event: message\ndata: {"a":1}\n\n');
  });

  it("acknowledges, then passes a tools note on as list_changed", async () => {
    const r = room();
    const env = { API_ORIGIN: "https://api", LIVE_GATE: "g", LIVE: { fetch: async () => ({ webSocket: r.socket }) } };
    const res = await listen(listenRequest(), env, {});
    assert.equal(res.headers.get("content-type"), "text/event-stream");
    const [ack] = await events(res, 1);
    assert.equal(ack.method, "notifications/subscriptions/acknowledged");
    assert.deepEqual(ack.params.notifications, { toolsListChanged: true });
    assert.equal(ack.params._meta["io.modelcontextprotocol/subscriptionId"], 7);
    r.say({ topic: "orders" });
    r.say({ topic: "tools" });
    const [changed] = await events(res, 1);
    assert.equal(changed.method, "notifications/tools/list_changed");
    await res.body.cancel();
  });

  it("tells an app on an older list at once", async () => {
    check.body = { stale: true, expires_in: 3600 };
    const env = { API_ORIGIN: "https://api", LIVE_GATE: "g", LIVE: { fetch: async () => ({ webSocket: room().socket }) } };
    const res = await listen(listenRequest(), env, {});
    const got = await events(res, 2);
    assert.deepEqual(got.map((m) => m.method), ["notifications/subscriptions/acknowledged", "notifications/tools/list_changed"]);
    await res.body.cancel();
  });

  it("refuses a token the API refuses, with where to sign in", async () => {
    check = { status: 401, body: { error: "x" } };
    const res = await listen(listenRequest(), { API_ORIGIN: "https://api" }, {});
    assert.equal(res.status, 401);
    assert.match(res.headers.get("www-authenticate"), /resource_metadata/);
  });

  it("refuses a body that is not the listen request", async () => {
    const res = await listen(listenRequest({ jsonrpc: "2.0", id: 1, method: "tools/call" }), { API_ORIGIN: "https://api" }, {});
    assert.equal(res.status, 400);
  });
});

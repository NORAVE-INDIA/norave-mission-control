/**
 * Mission Control by MCP (Phase 18, plan section 4, layer 2): Claude Code holds an update stream open
 * (`subscriptions/listen`, MCP 2026-07-28) and loads the tool list again the moment it hears the list changed. The
 * stream is held here, at the edge, on the live rooms, not on Cloud Run: there an open stream keeps a server running
 * and billed all day and is cut every 60 seconds. The token is checked once with the API; a "tools" note in the "mcp"
 * room (sent once per release whose tools changed) becomes `notifications/tools/list_changed`; the stream ends
 * gracefully when the access token's hour is up, and the app opens it again with its fresh token.
 */

export const LISTEN_METHOD = "subscriptions/listen";
const PING_MS = 25_000;
const MAX_LIFE_S = 3600;

/** True for an app opening its update stream. */
export function isListen(request) {
  return request.method === "POST" && new URL(request.url).pathname === "/mcp" && request.headers.get("mcp-method") === LISTEN_METHOD;
}

/** One server sent event carrying a JSON-RPC message. */
export function sse(message) {
  return `event: message\ndata: ${JSON.stringify(message)}\n\n`;
}

function jsonError(status, id, code, message) {
  return new Response(JSON.stringify({ jsonrpc: "2.0", id: id ?? null, error: { code, message } }), { status, headers: { "content-type": "application/json" } });
}

/** Answers `subscriptions/listen`. apiHeaders are the edge's own (origin secret, client address) for the API check. */
export async function listen(request, env, apiHeaders) {
  let body;
  try {
    body = await request.json();
  } catch {
    return jsonError(400, null, -32700, "The request is not JSON.");
  }
  if (body?.method !== LISTEN_METHOD) return jsonError(400, body?.id, -32020, "The Mcp-Method header does not match the request.");
  const id = body.id;
  const check = await fetch(new URL("/mcp/listen-check", env.API_ORIGIN), {
    headers: { ...apiHeaders, authorization: request.headers.get("authorization") ?? "" },
    signal: AbortSignal.timeout(5000),
  }).catch(() => null);
  if (!check) return jsonError(503, id, -32603, "Mission Control is not reachable just now.");
  if (check.status === 401) {
    return new Response(await check.text(), { status: 401, headers: { "content-type": "application/json", "www-authenticate": check.headers.get("www-authenticate") ?? "" } });
  }
  if (check.status !== 200) return jsonError(503, id, -32603, "Mission Control is not reachable just now.");
  const { stale, expires_in: expiresIn } = await check.json();

  const meta = { "io.modelcontextprotocol/subscriptionId": id };
  const wantsTools = body.params?.notifications?.toolsListChanged === true && Boolean(env.LIVE && env.LIVE_GATE);
  const { readable, writable } = new TransformStream();
  const writer = writable.getWriter();
  const enc = new TextEncoder();
  let done = false;
  let ws = null;
  let ping = null;
  let stop = null;
  const end = (graceful = false) => {
    if (done) return;
    if (graceful) writer.write(enc.encode(sse({ jsonrpc: "2.0", id, result: { resultType: "complete", _meta: meta } }))).catch(() => {});
    done = true;
    clearInterval(ping);
    clearTimeout(stop);
    try {
      ws?.close(1000, "done");
    } catch {
      // Already closed.
    }
    writer.close().catch(() => {});
  };
  const write = (text) => (done ? Promise.resolve() : writer.write(enc.encode(text)).catch(() => end()));
  const send = (message) => write(sse(message));
  const changed = () => send({ jsonrpc: "2.0", method: "notifications/tools/list_changed", params: { _meta: meta } });

  // The acknowledgement comes first and names only what this stream will send (MCP 2026-07-28).
  send({ jsonrpc: "2.0", method: "notifications/subscriptions/acknowledged", params: { _meta: meta, notifications: wantsTools ? { toolsListChanged: true } : {} } });
  if (wantsTools && stale) changed();

  if (wantsTools) {
    const up = await env.LIVE.fetch(new Request("https://live/connect?room=mcp", { headers: { upgrade: "websocket", "x-norave-live-gate": env.LIVE_GATE } })).catch(() => null);
    ws = up?.webSocket ?? null;
    if (ws) {
      ws.accept();
      ws.addEventListener("message", (e) => {
        try {
          if (JSON.parse(e.data).topic === "tools") changed();
        } catch {
          // Notes we do not read are skipped.
        }
      });
      ws.addEventListener("close", () => end());
    }
  }

  ping = setInterval(() => write(": ping\n\n"), PING_MS);
  stop = setTimeout(() => end(true), Math.max(5, Math.min(Number(expiresIn) || 0, MAX_LIFE_S)) * 1000);
  request.signal?.addEventListener?.("abort", () => end());
  return new Response(readable, { status: 200, headers: { "content-type": "text/event-stream", "cache-control": "no-cache, no-transform" } });
}

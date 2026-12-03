/**
 * norave-live (S12g): rooms that pass short notes to open screens the moment something changes, so a paid order shows
 * as paid without a refresh. A tab joins through Mission Control's or the store's own Worker, which checks who it is
 * and adds the gate secret; our APIs post notes with the notify secret. Idle tabs hibernate, so they cost nothing.
 */
import { DurableObject } from "cloudflare:workers";

import { bearer, isRoom, readNote, sameSecret } from "./rules.js";

const json = (status, body) => new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } });

export class LiveRoom extends DurableObject {
  constructor(ctx, env) {
    super(ctx, env);
    // A tab's keep alive ping is answered by Cloudflare itself, so the room stays asleep (and costs nothing) between notes.
    ctx.setWebSocketAutoResponse(new WebSocketRequestResponsePair("ping", "pong"));
  }

  async fetch(request) {
    if (request.headers.get("upgrade") === "websocket") {
      const [client, server] = Object.values(new WebSocketPair());
      this.ctx.acceptWebSocket(server);
      return new Response(null, { status: 101, webSocket: client });
    }
    const note = await request.text();
    let sent = 0;
    for (const ws of this.ctx.getWebSockets()) {
      try {
        ws.send(note);
        sent++;
      } catch {
        // A tab that went away while sending is simply skipped; it catches up when it comes back.
      }
    }
    return json(200, { sent });
  }

  // Tabs send nothing we act on (their ping is answered without waking the room).
  webSocketMessage() {}

  webSocketClose(ws, code, reason) {
    try {
      ws.close(code, reason);
    } catch {
      // Already closed.
    }
  }
}

export default {
  async fetch(request, env) {
    if (!env.LIVE_SECRET || !env.LIVE_GATE) return json(503, { error: "not set up" });
    const url = new URL(request.url);

    if (url.pathname === "/notify" && request.method === "POST") {
      if (!sameSecret(bearer(request.headers.get("authorization")), env.LIVE_SECRET)) return json(401, { error: "unauthorised" });
      const body = await request.json().catch(() => null);
      const read = readNote(body);
      if (!read) return json(400, { error: "not a note" });
      const room = env.ROOMS.get(env.ROOMS.idFromName(read.room));
      return room.fetch("https://room/broadcast", { method: "POST", body: JSON.stringify(read.note) });
    }

    if (url.pathname === "/connect" && request.headers.get("upgrade") === "websocket") {
      if (!sameSecret(request.headers.get("x-norave-live-gate") ?? "", env.LIVE_GATE)) return json(401, { error: "unauthorised" });
      const name = url.searchParams.get("room");
      if (!isRoom(name)) return json(400, { error: "no such room" });
      return env.ROOMS.get(env.ROOMS.idFromName(name)).fetch(request);
    }

    return json(404, { error: "not found" });
  },
};

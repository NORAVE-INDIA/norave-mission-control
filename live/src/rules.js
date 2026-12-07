/**
 * The rules of the live rooms (S12g), kept apart from the Cloudflare parts so they are tested with plain node.
 * A note says only what kind of thing changed and its reference (an order number), never personal data.
 */

/** The kinds of change a screen may be told about. */
export const TOPICS = ["orders", "complaints", "stock", "batches", "news", "tools"];

/**
 * Rooms: "mc" for every Mission Control tab, "order-<id>" for one shopper's open order page, and "mcp" for the update
 * streams of apps connected by MCP (Phase 18), told "tools" when a release changes the tool list.
 */
const ROOM = /^(mc|mcp|order-[0-9a-f-]{36})$/;
const REF = /^[A-Za-z0-9-]{0,40}$/;

/** A note as it will be sent to the tabs, or null when it is not one we send. */
export function readNote(body) {
  if (!body || typeof body !== "object") return null;
  const { room, topic, ref = "" } = body;
  if (typeof room !== "string" || !ROOM.test(room)) return null;
  if (!TOPICS.includes(topic)) return null;
  if (typeof ref !== "string" || !REF.test(ref)) return null;
  return { room, note: { topic, ref } };
}

/** Whether a room name is one the rooms take. */
export function isRoom(room) {
  return typeof room === "string" && ROOM.test(room);
}

/** Compares two secrets in time that does not depend on where they differ. False when either is missing or short. */
export function sameSecret(a, b) {
  if (typeof a !== "string" || typeof b !== "string" || a.length < 32 || a.length !== b.length) return false;
  let diff = 0;
  for (let i = 0; i < a.length; i++) diff |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return diff === 0;
}

/** The secret from "Authorization: Bearer <secret>", or "". */
export function bearer(header) {
  const m = /^Bearer (\S+)$/.exec(header ?? "");
  return m ? m[1] : "";
}

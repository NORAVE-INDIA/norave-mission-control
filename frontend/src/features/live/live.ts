/**
 * Live updates (S12g): what a change note from the live room means for the screens. A note names only the kind of
 * change; the matching screens reload through the normal API with the person's own role.
 */

export type Note = { topic: string; ref?: string };

/** The cached data each kind of change makes old: an order changes its list, the dashboard, the news dots and batches.
 * ["dashboard"] is the dashboard's overview (13d), which reads orders, stock and batches. */
export const TOPIC_KEYS: Record<string, readonly (readonly string[])[]> = {
  orders: [["orders"], ["news"], ["batches"], ["people"], ["finance", "invoices"], ["delivery"], ["dashboard"]],
  complaints: [["complaints"], ["news"]],
  stock: [["catalog"], ["news"], ["dashboard"]],
  batches: [["batches"], ["catalog"], ["people"], ["news"], ["dashboard"]],
  news: [["news"]],
};

/** Opens in a row that fail before the tab stops trying until it is looked at again (a signed out tab). */
export const GIVE_UP_AFTER = 5;

/** Every key, for the one catch up after a dropped connection comes back. */
export const ALL_KEYS = [...new Map(Object.values(TOPIC_KEYS).flat().map((k) => [k.join("/"), k])).values()];

/** A note from the room, or null for anything else (a pong, a broken message). */
export function readNote(data: unknown): Note | null {
  if (typeof data !== "string" || data === "pong") return null;
  try {
    const n = JSON.parse(data) as unknown;
    return n && typeof n === "object" && typeof (n as Note).topic === "string" && (n as Note).topic in TOPIC_KEYS ? (n as Note) : null;
  } catch {
    return null;
  }
}

/**
 * Where to open the live connection: /live on this site, which the edge Worker passes to the room after checking the
 * session. A local run has no edge Worker, so there is none unless NEXT_PUBLIC_LIVE_URL names one.
 */
export function liveAddress(loc: { protocol: string; host: string; hostname: string }, override?: string): string | null {
  if (override) return override;
  if (loc.hostname === "localhost" || loc.hostname === "127.0.0.1") return null;
  return `${loc.protocol === "https:" ? "wss:" : "ws:"}//${loc.host}/live`;
}

/** The wait before trying again after a drop: 1, 2, 4 and up to 30 seconds. */
export function retryAfter(tries: number): number {
  return Math.min(30_000, 1000 * 2 ** Math.min(tries, 5));
}

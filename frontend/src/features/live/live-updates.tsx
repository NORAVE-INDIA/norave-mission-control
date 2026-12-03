"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";

import { ALL_KEYS, GIVE_UP_AFTER, TOPIC_KEYS, liveAddress, readNote, retryAfter } from "./live";

/** Keeps a phone's connection open through mobile networks; not a poll, nothing is asked for. */
const KEEP_OPEN_MS = 50_000;

/**
 * The one live connection of the signed in app (S12g). A note makes its screens reload at once; after a dropped
 * connection comes back, everything reloads once to catch up. Nothing is ever asked for on a timer.
 */
export function LiveUpdates() {
  const qc = useQueryClient();
  useEffect(() => {
    const address = liveAddress(window.location, process.env.NEXT_PUBLIC_LIVE_URL);
    if (!address) return;
    let ws: WebSocket | null = null;
    let tries = 0;
    let dropped = false;
    let retry: ReturnType<typeof setTimeout> | undefined;
    let keepOpen: ReturnType<typeof setInterval> | undefined;
    let stopped = false;
    const refresh = (keys: readonly (readonly string[])[]) => keys.forEach((queryKey) => void qc.invalidateQueries({ queryKey }));

    const open = () => {
      ws = new WebSocket(address);
      ws.onopen = () => {
        tries = 0;
        if (dropped) refresh(ALL_KEYS);
        dropped = false;
        keepOpen = setInterval(() => ws?.readyState === WebSocket.OPEN && ws.send("ping"), KEEP_OPEN_MS);
      };
      ws.onmessage = (e) => {
        const note = readNote(e.data);
        if (note) refresh(TOPIC_KEYS[note.topic]);
      };
      ws.onclose = () => {
        clearInterval(keepOpen);
        if (stopped) return;
        dropped = true;
        // Failing again and again (signed out, or the room is down): rest until the person comes back to the tab.
        if (tries >= GIVE_UP_AFTER) return;
        retry = setTimeout(open, retryAfter(tries++));
      };
    };
    const onLook = () => {
      if (document.visibilityState === "visible" && tries >= GIVE_UP_AFTER && ws?.readyState !== WebSocket.OPEN) {
        tries = 0;
        open();
      }
    };
    open();
    document.addEventListener("visibilitychange", onLook);
    return () => {
      stopped = true;
      document.removeEventListener("visibilitychange", onLook);
      clearTimeout(retry);
      clearInterval(keepOpen);
      ws?.close();
    };
  }, [qc]);
  return null;
}

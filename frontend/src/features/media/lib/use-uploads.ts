"use client";

import { useCallback, useEffect, useReducer, useRef } from "react";

import { ApiError, errorMessage } from "@/lib/api/client";

import { confirmUpload, discardUpload, requestUpload, useRefreshMedia } from "../api/hooks";
import { checkFile } from "./files";
import { putFile } from "./put-file";
import { canSave, isRetryable, summarise, uploadReducer, type UploadItem } from "./upload-state";

const UPLOADS_AT_ONCE = 3;
const PROCESSING_AT_ONCE = 2;

function isAbort(e: unknown): boolean {
  return e instanceof DOMException && e.name === "AbortError";
}

/** Plain words for a failed step: the API's own sentence, or the sentence the upload step wrote. */
function reason(e: unknown): string {
  return e instanceof Error && !(e instanceof ApiError) && e.name !== "TypeError" ? e.message : errorMessage(e);
}

const DISCARD_FAILED = "That upload could not be discarded. Try removing it again.";

/** Tells the server to throw away an upload that was never added. Returns a plain problem, or null when it is gone. */
async function discardOnServer(assetId: string): Promise<string | null> {
  try {
    await discardUpload(assetId);
    return null;
  } catch (e) {
    // Not found means there is nothing left to discard.
    return e instanceof ApiError && e.status === 404 ? null : DISCARD_FAILED;
  }
}

/**
 * The files being added: checks each one, sends it straight to storage with progress,
 * and after the person describes them asks the server to check and process each.
 * Everything in flight is stopped when the person cancels or leaves the page.
 */
export function useUploads(onSaved: (count: number) => void, onProblem?: (message: string) => void) {
  const [items, dispatch] = useReducer(uploadReducer, [] as UploadItem[]);
  const itemsRef = useRef(items);
  useEffect(() => {
    itemsRef.current = items;
  });
  const refresh = useRefreshMedia();
  const refreshRef = useRef(refresh);
  const savedRef = useRef(onSaved);
  const problemRef = useRef(onProblem);
  useEffect(() => {
    refreshRef.current = refresh;
    savedRef.current = onSaved;
    problemRef.current = onProblem;
  });

  const files = useRef(new Map<string, File>());
  const controllers = useRef(new Map<string, AbortController>());
  const previews = useRef(new Map<string, string>());
  /** Upload ids handed out by the server, kept from the moment they arrive so a cancel can discard them. */
  const tickets = useRef(new Map<string, string>());
  /** Uploads the server itself refused when adding them. It has already thrown those away. */
  const refused = useRef(new Set<string>());
  const waiting = useRef<string[]>([]);
  const running = useRef(0);

  const release = useCallback((key: string) => {
    controllers.current.get(key)?.abort();
    controllers.current.delete(key);
    files.current.delete(key);
    const url = previews.current.get(key);
    if (url) URL.revokeObjectURL(url);
    previews.current.delete(key);
    tickets.current.delete(key);
    refused.current.delete(key);
    waiting.current = waiting.current.filter((k) => k !== key);
  }, []);

  const uploadOne = useCallback(async (key: string) => {
    const file = files.current.get(key);
    if (!file) return;
    const controller = new AbortController();
    controllers.current.set(key, controller);
    try {
      const ticket = await requestUpload(file, controller.signal);
      tickets.current.set(key, ticket.id);
      await putFile({
        url: ticket.upload_url,
        headers: ticket.headers,
        file,
        signal: controller.signal,
        onProgress: (progress) => dispatch({ type: "progress", key, progress }),
      });
      dispatch({ type: "uploaded", key, assetId: ticket.id });
    } catch (e) {
      if (!isAbort(e) && !controller.signal.aborted) dispatch({ type: "failed", key, error: reason(e) });
    } finally {
      controllers.current.delete(key);
    }
  }, []);

  const pumpAgain = useRef<() => void>(() => {});
  const pump = useCallback(() => {
    while (running.current < UPLOADS_AT_ONCE && waiting.current.length > 0) {
      const key = waiting.current.shift();
      if (!key) break;
      running.current += 1;
      void uploadOne(key).finally(() => {
        running.current -= 1;
        pumpAgain.current();
      });
    }
  }, [uploadOne]);
  useEffect(() => {
    pumpAgain.current = pump;
  }, [pump]);

  const add = useCallback(
    (picked: File[]) => {
      const fresh: UploadItem[] = picked.map((file) => {
        const key = crypto.randomUUID();
        const problem = checkFile(file);
        const base = { key, name: file.name, size: file.size, alt: "", assetId: null, progress: 0 };
        if (problem) return { ...base, previewUrl: "", status: "failed", error: problem };
        const previewUrl = URL.createObjectURL(file);
        files.current.set(key, file);
        previews.current.set(key, previewUrl);
        waiting.current.push(key);
        return { ...base, previewUrl, status: "uploading", error: null };
      });
      dispatch({ type: "add", items: fresh });
      pump();
    },
    [pump],
  );

  /**
   * Takes one file out. An upload the server already knows about is discarded there first,
   * so it stops counting towards the pending limit. If that fails the row stays, with a quiet
   * message, and can be removed again.
   */
  const remove = useCallback(
    (key: string) => {
      const item = itemsRef.current.find((i) => i.key === key);
      if (!item || item.status === "processing") return;
      const assetId = refused.current.has(key) ? null : (item.assetId ?? tickets.current.get(key) ?? null);
      const finish = () => {
        release(key);
        dispatch({ type: "remove", key });
      };
      if (!assetId || item.status === "done") {
        finish();
        return;
      }
      controllers.current.get(key)?.abort();
      void discardOnServer(assetId).then((problem) => {
        if (problem) dispatch({ type: "failed", key, error: problem });
        else finish();
      });
    },
    [release],
  );

  /** Closes the dialog: stops everything, and discards uploads the server holds that were not added. */
  const clear = useCallback(() => {
    const held = itemsRef.current.filter((i) => i.status !== "done" && !refused.current.has(i.key)).map((i) => i.assetId ?? tickets.current.get(i.key) ?? null);
    for (const key of new Set([...previews.current.keys(), ...controllers.current.keys(), ...itemsRef.current.map((i) => i.key)])) release(key);
    waiting.current = [];
    dispatch({ type: "clear" });
    const ids = held.filter((id): id is string => id !== null);
    if (ids.length === 0) return;
    void Promise.all(ids.map(discardOnServer)).then((results) => {
      if (results.some((r) => r !== null)) problemRef.current?.("Some cancelled uploads could not be discarded. They clear themselves within an hour.");
    });
  }, [release]);

  const setAlt = useCallback((key: string, alt: string) => dispatch({ type: "alt", key, alt }), []);

  /** Asks the server to check and process every uploaded, described image. */
  const saveAll = useCallback(async () => {
    const queue = itemsRef.current.filter(canSave);
    let saved = 0;
    let next = 0;
    const worker = async () => {
      while (next < queue.length) {
        const item = queue[next++];
        if (!item.assetId) continue;
        dispatch({ type: "processing", key: item.key });
        const controller = new AbortController();
        controllers.current.set(item.key, controller);
        try {
          await confirmUpload(item.assetId, item.alt.trim(), controller.signal);
          dispatch({ type: "done", key: item.key });
          saved += 1;
        } catch (e) {
          if (controller.signal.aborted) continue;
          // A dropped connection, a timeout or a server problem can work next time. A refusal cannot.
          const retry = isRetryable(e);
          if (!retry) refused.current.add(item.key);
          dispatch({ type: retry ? "retry" : "failed", key: item.key, error: errorMessage(e) });
        } finally {
          controllers.current.delete(item.key);
        }
      }
    };
    await Promise.all(Array.from({ length: Math.min(PROCESSING_AT_ONCE, queue.length) }, worker));
    await refreshRef.current();
    if (saved > 0) savedRef.current(saved);
  }, []);

  useEffect(() => {
    const c = controllers.current;
    const p = previews.current;
    return () => {
      for (const ctl of c.values()) ctl.abort();
      for (const url of p.values()) URL.revokeObjectURL(url);
    };
  }, []);

  return { items, summary: summarise(items), add, remove, clear, setAlt, saveAll };
}

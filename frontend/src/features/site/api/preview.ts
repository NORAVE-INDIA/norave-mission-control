"use client";

import { useMutation } from "@tanstack/react-query";
import { z } from "zod";

import { ApiError, apiSend } from "@/lib/api/client";

const previewLinkSchema = z.object({ url: z.string(), expires_at: z.string() });

/** Asks for a short lived link that shows the saved draft on the store, or with orPublished the published site when no draft waits. */
export function usePreviewLink(orPublished = false) {
  return useMutation({ mutationFn: () => apiSend("POST", `/v1/site/preview-link${orPublished ? "?published=1" : ""}`, {}, previewLinkSchema) });
}

const WORDS: Record<string, string> = {
  NOTHING_TO_PREVIEW: "There is nothing to preview yet. Make a change and save it first.",
  PREVIEW_NOT_SET_UP: "Previewing is not set up yet.",
  RATE_LIMITED: "Too many previews just now. Wait a moment and try again.",
  FORBIDDEN: "You are not allowed to preview. Ask an owner for access.",
};

/** Plain words for why a preview link could not be made. */
export function previewMessage(e: unknown): string {
  return (e instanceof ApiError && WORDS[e.code]) || "The preview could not be opened. Please try again.";
}

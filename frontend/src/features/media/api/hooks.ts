"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { answerSchema } from "@/components/shared/ai-words";
import { apiGet, apiSend, noContent } from "@/lib/api/client";

import { toApiQuery, type MediaFilters } from "../lib/filters";
import { mediaKeys } from "./keys";
import { mediaAssetSchema, mediaListSchema, uploadTicketSchema, type CropRect, type MediaList } from "./schemas";

/** Image processing runs inside these requests and can take close to a minute. */
/** The server reads, checks and stores the file, so it gets longer than the usual 10 seconds. */
export const PROCESSING_TIMEOUT_MS = 60_000;

/**
 * The previous page stays on screen while the next one loads, but only inside the same tab.
 * Switching between the library and the trash shows the skeleton instead of the other tab's images.
 */
export function keepWithinView(view: MediaFilters["view"], previous: MediaList | undefined, previousQuery: { queryKey: readonly unknown[] } | undefined): MediaList | undefined {
  const before = previousQuery?.queryKey[2] as { view?: string } | undefined;
  return before?.view === view ? previous : undefined;
}

/** One page of the library or the trash. */
export function useMediaList(filters: MediaFilters, enabled: boolean) {
  const { asset: _open, ...listFilters } = filters;
  void _open;
  return useQuery({
    queryKey: mediaKeys.list(listFilters),
    queryFn: ({ signal }) => apiGet(`/v1/media?${toApiQuery(filters)}`, mediaListSchema, signal),
    enabled,
    placeholderData: (previous, previousQuery) => keepWithinView(filters.view, previous, previousQuery),
  });
}

export function useMediaAsset(id: string | null) {
  return useQuery({
    queryKey: mediaKeys.detail(id ?? ""),
    queryFn: ({ signal }) => apiGet(`/v1/media/${encodeURIComponent(id ?? "")}`, mediaAssetSchema, signal),
    enabled: id !== null,
  });
}

/** Asks for a place to put one file. */
export function requestUpload(file: { name: string; type: string; size: number }, signal?: AbortSignal) {
  return apiSend("POST", "/v1/media/uploads", { filename: file.name, content_type: file.type, size_bytes: file.size }, uploadTicketSchema, { signal });
}

/** Checks the uploaded file, makes the sizes and adds it to the library. */
export function confirmUpload(id: string, altText: string, signal?: AbortSignal) {
  return apiSend("POST", `/v1/media/${encodeURIComponent(id)}/confirm`, { alt_text: altText }, mediaAssetSchema, { timeoutMs: PROCESSING_TIMEOUT_MS, signal });
}

/** Throws away an upload that was never added, so it does not count towards the pending limit. */
export function discardUpload(id: string) {
  return apiSend("DELETE", `/v1/media/uploads/${encodeURIComponent(id)}`, undefined, noContent);
}

export function useRefreshMedia() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: mediaKeys.all });
}

export function useUpdateMedia() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: { id: string; alt_text?: string; crops?: Record<string, CropRect> }) =>
      apiSend("PATCH", `/v1/media/${encodeURIComponent(id)}`, body, mediaAssetSchema, body.crops ? { timeoutMs: PROCESSING_TIMEOUT_MS } : undefined),
    onSuccess: (asset) => {
      qc.setQueryData(mediaKeys.detail(asset.id), asset);
      return qc.invalidateQueries({ queryKey: mediaKeys.lists() });
    },
  });
}

export function useDeleteMedia() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, force }: { id: string; force: boolean }) =>
      apiSend("DELETE", `/v1/media/${encodeURIComponent(id)}${force ? "?force=true" : ""}`, undefined, noContent),
    onSuccess: () => qc.invalidateQueries({ queryKey: mediaKeys.all }),
  });
}

export function useRestoreMedia() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiSend("POST", `/v1/media/${encodeURIComponent(id)}/restore`, undefined, mediaAssetSchema),
    onSuccess: () => qc.invalidateQueries({ queryKey: mediaKeys.all }),
  });
}

/** A photo's description written by AI from the photo itself, unsaved (E8c). */
export function describePhoto(id: string) {
  return apiSend("POST", "/v1/ai/alt", { media_id: id }, answerSchema, { timeoutMs: 55_000 });
}

"use client";

import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { storeCollection } from "@/features/catalog/api/collection-hooks";
import { collectionSchema, type Collection } from "@/features/catalog/api/collection-schemas";
import { storeProduct } from "@/features/catalog/api/hooks";
import { peopleKeys } from "@/features/people/api/hooks";
import { productSchema, type Product } from "@/features/catalog/api/schemas";
import { apiGet, apiSend, noContent } from "@/lib/api/client";

import { basePath, type Target } from "../lib/target";
import { publishKeys } from "./keys";
import { diffSchema, restoreResultSchema, versionListSchema, type DiffSide } from "./schemas";

/** The calls that change what a person sees on the store. Each is a POST under the target's address. */
export type PublishAction = "publish" | "unpublish" | "archive" | "unarchive" | "discard-changes";

/** Body of a call. `version` is the product or collection version, `revision` is the site draft revision. */
export type ActionBody = { version?: number; revision?: number; note?: string };

const RESPONSE = { product: productSchema, collection: collectionSchema, site: z.unknown() } as const;

/** Every cache a publish can change: the thing itself, its lists, its versions and the queue. */
export function refreshAfterPublish(qc: QueryClient, t: Target) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: ["catalog"] }),
    qc.invalidateQueries({ queryKey: ["site"] }),
    qc.invalidateQueries({ queryKey: publishKeys.all(t) }),
    qc.invalidateQueries({ queryKey: ["outbox"] }),
    // The people and lists screens show product and collection names.
    qc.invalidateQueries({ queryKey: peopleKeys.all }),
  ]);
}

async function keep(qc: QueryClient, t: Target, data: unknown) {
  if (t.kind === "product") await storeProduct(qc, data as Product);
  else if (t.kind === "collection") await storeCollection(qc, data as Collection);
  await refreshAfterPublish(qc, t);
}

/**
 * Publishing saves the version, tells the store and (in production) pings search engines in one request, which can
 * pass the usual 10 seconds on a slow link; waiting less showed "could not be reached" for a publish that worked.
 */
export const PUBLISH_TIMEOUT_MS = 30_000;

/** Publish, Unpublish, Archive, Unarchive or Discard changes. Every call carries an Idempotency-Key. Only Publish uses it (a repeat returns the first result); the other moves are refused with a plain message when repeated. */

export function usePublishAction(t: Target, action: PublishAction) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ key, body }: { key: string; body: ActionBody }): Promise<unknown> =>
      action === "discard-changes" && t.kind === "site"
        ? apiSend("DELETE", "/v1/site/draft", undefined, noContent, { timeoutMs: PUBLISH_TIMEOUT_MS })
        : apiSend("POST", `${basePath(t)}/${action}`, body, RESPONSE[t.kind], { headers: { "Idempotency-Key": key }, timeoutMs: PUBLISH_TIMEOUT_MS }),
    onSuccess: (data) => keep(qc, t, data),
  });
}

export function useVersions(t: Target, page: number, size: number, enabled: boolean) {
  return useQuery({
    queryKey: publishKeys.versions(t, page, size),
    queryFn: ({ signal }) => apiGet(`${basePath(t)}/versions?page=${page}&size=${size}`, versionListSchema, signal),
    enabled,
    placeholderData: (previous) => previous,
  });
}

const sideText = (s: DiffSide) => String(s);

/** The difference between two sides. Each is a version number, "live" or "draft". */
export function useDiff(t: Target, from: DiffSide, to: DiffSide, enabled: boolean) {
  return useQuery({
    queryKey: publishKeys.diff(t, sideText(from), sideText(to)),
    queryFn: ({ signal }) => apiGet(`${basePath(t)}/diff?from=${encodeURIComponent(sideText(from))}&to=${encodeURIComponent(sideText(to))}`, diffSchema, signal),
    enabled,
  });
}

/** Brings an old version into the working copy. Nothing goes live until Publish. */
export function useRestoreVersion(t: Target) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ n, body }: { n: number; body: { version?: number; replace_draft?: boolean } }) => apiSend("POST", `${basePath(t)}/versions/${n}/restore`, body, restoreResultSchema),
    onSuccess: () => refreshAfterPublish(qc, t),
  });
}

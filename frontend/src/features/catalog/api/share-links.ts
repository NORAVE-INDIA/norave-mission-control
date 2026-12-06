import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { apiGet, apiSend } from "@/lib/api/client";
import { env } from "@/lib/env";

/** Share links (Phase 17a): the lookbook or a collection shared as a private link, switched off at once, never deleted. */
export const shareLinkSchema = z.object({
  id: z.string(),
  name: z.string(),
  kind: z.enum(["lookbook", "collection"]),
  collection_id: z.string().nullable(),
  collection_name: z.string(),
  key: z.string(),
  gate: z.boolean(),
  ends_at: z.string().nullable(),
  active: z.boolean(),
  live: z.boolean(),
  version: z.number(),
  updated_by_name: z.string(),
  updated_at: z.string(),
});
export type ShareLink = z.infer<typeof shareLinkSchema>;

export type ShareInput = { name: string; kind: ShareLink["kind"]; collection_id: string; gate: boolean; ends_at: string | null; version: number };

/** The address a visitor opens: the store, /s/, the link's key. */
export function shareUrl(key: string): string {
  return `${env.NEXT_PUBLIC_STORE_URL.replace(/\/$/, "")}/s/${key}`;
}

export const shareKeys = {
  all: ["catalog", "share-links"] as const,
  list: () => [...shareKeys.all, "list"] as const,
};

export function useShareLinks() {
  return useQuery({
    queryKey: shareKeys.list(),
    queryFn: ({ signal }) => apiGet("/v1/share-links", z.object({ items: z.array(shareLinkSchema) }), signal),
    staleTime: 30_000,
  });
}

/** One visit to a link (Phase 17c): the checked email ("" without a gate), when, and time on the page. */
export const shareOpeningSchema = z.object({
  id: z.string(),
  email: z.string(),
  opened_at: z.string(),
  last_seen_at: z.string(),
  seconds: z.number(),
  looks: z.array(z.string()),
});
export type ShareOpening = z.infer<typeof shareOpeningSchema>;

/** Who opened a link, newest first; only owners, admins and editors may read it (the emails are people's). */
export function useShareOpenings(id: string, enabled: boolean) {
  return useQuery({
    queryKey: [...shareKeys.all, "openings", id],
    queryFn: ({ signal }) => apiGet(`/v1/share-links/${encodeURIComponent(id)}/openings`, z.object({ items: z.array(shareOpeningSchema) }), signal),
    enabled,
    staleTime: 30_000,
  });
}

function keep(qc: ReturnType<typeof useQueryClient>, saved: ShareLink) {
  qc.setQueryData<{ items: ShareLink[] }>(shareKeys.list(), (old) =>
    old ? { items: old.items.some((l) => l.id === saved.id) ? old.items.map((l) => (l.id === saved.id ? saved : l)) : [saved, ...old.items] } : old,
  );
  void qc.invalidateQueries({ queryKey: shareKeys.list() });
}

/** Makes a link (no id) or saves its name, gate and end over the version the editor read. */
export function useSaveShareLink() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: ShareInput & { id?: string }) =>
      id ? apiSend("PUT", `/v1/share-links/${encodeURIComponent(id)}`, body, shareLinkSchema) : apiSend("POST", "/v1/share-links", body, shareLinkSchema),
    onSuccess: (saved) => keep(qc, saved),
  });
}

/** Switches a link on or off, at once. */
export function useSetShareLinkActive() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, active }: { id: string; active: boolean }) => apiSend("POST", `/v1/share-links/${encodeURIComponent(id)}/active`, { active }, shareLinkSchema),
    onSuccess: (saved) => keep(qc, saved),
  });
}

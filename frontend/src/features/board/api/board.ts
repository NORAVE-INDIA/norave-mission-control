"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { ApiError, apiGet, apiSend } from "@/lib/api/client";

/** The team board (Phase 12e): cards in To do, Doing and Done. Every role reads it; every role but viewer adds and moves. */

export const LANES = ["todo", "doing", "done"] as const;
export type Lane = (typeof LANES)[number];
export const LANE_WORDS: Record<Lane, string> = { todo: "To do", doing: "Doing", done: "Done" };

const cardSchema = z.object({
  id: z.string(),
  title: z.string(),
  note: z.string(),
  lane: z.enum(LANES),
  for_id: z.string(),
  for_name: z.string(),
  due_on: z.string(),
  late: z.boolean(),
  link: z.string(),
  version: z.number(),
  created_by_name: z.string(),
  created_at: z.string(),
  updated_by_name: z.string(),
  updated_at: z.string(),
  moved_at: z.string(),
  can_change: z.boolean(),
});
export type Card = z.infer<typeof cardSchema>;

const boardSchema = z.object({
  cards: z.array(cardSchema),
  people: z.array(z.object({ id: z.string(), name: z.string(), role: z.string() })),
  can_add: z.boolean(),
  me: z.string(),
});
export type Board = z.infer<typeof boardSchema>;

export type CardInput = { version: number; title: string; note: string; lane?: Lane; for_id: string; due_on: string; link: string };

export const boardKeys = { all: ["board"] as const };

export function useBoard(enabled = true) {
  return useQuery({ queryKey: boardKeys.all, queryFn: ({ signal }) => apiGet("/v1/board", boardSchema, signal), enabled });
}

/** Every change answers the whole board as it is now; a refusal (someone changed it first) reads it again. */
function useBoardChange<V>(send: (v: V) => Promise<Board>) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: send,
    onSuccess: (b) => qc.setQueryData(boardKeys.all, b),
    onError: (e) => (e instanceof ApiError && (e.status === 409 || e.status === 404) ? qc.invalidateQueries({ queryKey: boardKeys.all }) : undefined),
  });
}

export function useSaveCard() {
  return useBoardChange(({ id, ...body }: CardInput & { id?: string }) =>
    id ? apiSend("PUT", `/v1/board/cards/${encodeURIComponent(id)}`, body, boardSchema) : apiSend("POST", "/v1/board/cards", body, boardSchema),
  );
}

export function useMoveCard() {
  return useBoardChange(({ id, version, lane }: { id: string; version: number; lane: Lane }) =>
    apiSend("POST", `/v1/board/cards/${encodeURIComponent(id)}/move`, { version, lane }, boardSchema),
  );
}

export function useRemoveCard() {
  return useBoardChange(({ id, version }: { id: string; version: number }) =>
    apiSend("POST", `/v1/board/cards/${encodeURIComponent(id)}/remove`, { version }, boardSchema),
  );
}

/** A page of this Mission Control as a path: its own full address (pasted from the address bar) loses the site. */
export function pagePath(link: string, origin: string): string {
  const t = link.trim();
  return origin && t.startsWith(`${origin}/`) ? t.slice(origin.length) : t;
}

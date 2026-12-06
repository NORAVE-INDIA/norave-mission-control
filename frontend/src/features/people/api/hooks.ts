"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import type { DownloadFormat } from "@/components/shared/download-menu";
import { apiDownload, apiGet, apiSend, noContent, saveDownload } from "@/lib/api/client";

import { accountCountsSchema, daysSchema, listsSchema, mergedSchema, ofVisitSchema, personDetailSchema, personListSchema, signedOutSchema, toldSchema } from "./schemas";

export const peopleKeys = {
  all: ["people"] as const,
  lists: () => [...peopleKeys.all, "list"] as const,
  list: (query: string) => [...peopleKeys.lists(), query] as const,
  details: () => [...peopleKeys.all, "detail"] as const,
  detail: (id: string) => [...peopleKeys.details(), id] as const,
  ofVisits: () => [...peopleKeys.all, "of-visit"] as const,
  ofVisit: (visitId: string) => [...peopleKeys.ofVisits(), visitId] as const,
  boards: () => [...peopleKeys.all, "board"] as const,
  accounts: () => [...peopleKeys.all, "accounts"] as const,
  board: () => [...peopleKeys.boards(), "all"] as const,
  days: (kind: string, id: string, from: string, to: string) => [...peopleKeys.boards(), "days", kind, id, from, to] as const,
};

/** One page of people. `query` is the address part from peopleQuery. */
export function usePeople(query: string) {
  return useQuery({
    queryKey: peopleKeys.list(query),
    queryFn: ({ signal }) => apiGet(`/v1/people?${query}`, personListSchema, signal),
    placeholderData: (previous) => previous,
  });
}

/** One person. Opening a full contact is written to the audit log, so it is not asked again on window focus. */
export function usePerson(id: string | null) {
  return useQuery({
    queryKey: peopleKeys.detail(id ?? ""),
    queryFn: ({ signal }) => apiGet(`/v1/people/${encodeURIComponent(id ?? "")}`, personDetailSchema, signal),
    enabled: id !== null,
    refetchOnWindowFocus: false,
  });
}

/** The person a visit belongs to, for the link in the visit's side panel. Only asked when allowed to look. */
export function usePersonOfVisit(visitId: string | null, enabled: boolean) {
  return useQuery({
    queryKey: peopleKeys.ofVisit(visitId ?? ""),
    queryFn: ({ signal }) => apiGet(`/v1/people/of-visit/${encodeURIComponent(visitId ?? "")}`, ofVisitSchema, signal),
    enabled: enabled && visitId !== null,
  });
}

/** Every list that has people on it. */
export function useLists() {
  return useQuery({ queryKey: peopleKeys.board(), queryFn: ({ signal }) => apiGet("/v1/lists", listsSchema, signal) });
}

/** Joins per day of one list. */
export function useListDays(kind: string | null, id: string | null, from: string, to: string) {
  return useQuery({
    queryKey: peopleKeys.days(kind ?? "", id ?? "", from, to),
    queryFn: ({ signal }) => apiGet(`/v1/lists/${kind}/${encodeURIComponent(id ?? "")}/days?${new URLSearchParams({ from, to })}`, daysSchema, signal),
    enabled: kind !== null && id !== null,
    placeholderData: (previous) => previous,
  });
}

/** Marks everyone still untold on a list as told. */
export function useMarkTold(kind: string, id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiSend("POST", `/v1/lists/${kind}/${encodeURIComponent(id)}/told`, undefined, toldSchema),
    onSuccess: () => qc.invalidateQueries({ queryKey: peopleKeys.all }),
  });
}

/** Saves the list as a file on this device. Asks for a fresh code or password first (the dialog opens by itself). */
export function useDownloadList(kind: string, id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (format: DownloadFormat) => saveDownload(await apiDownload(`/v1/lists/${kind}/${encodeURIComponent(id)}/export?format=${format}`)),
    onSuccess: () => qc.invalidateQueries({ queryKey: peopleKeys.all }),
  });
}

/** Removes a person. Asks for a fresh code or password first. */
export function useRemovePerson() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiSend("DELETE", `/v1/people/${encodeURIComponent(id)}`, undefined, noContent),
    onSuccess: (_data, id) => {
      // The person is gone: drop their detail instead of refetching it (that would answer "not here" behind the dialog).
      qc.removeQueries({ queryKey: peopleKeys.detail(id) });
      void qc.invalidateQueries({ queryKey: peopleKeys.lists() });
      void qc.invalidateQueries({ queryKey: peopleKeys.boards() });
      void qc.invalidateQueries({ queryKey: peopleKeys.ofVisits() });
    },
  });
}

/** Accounts whose email, name or number matches, for picking the one to merge into (Phase 6b). Asked from 2 letters. */
export function useAccountSearch(q: string) {
  const query = new URLSearchParams({ account: "yes", q, page: "1", size: "10" }).toString();
  return useQuery({
    queryKey: peopleKeys.list(query),
    queryFn: ({ signal }) => apiGet(`/v1/people?${query}`, personListSchema, signal),
    enabled: q.trim().length >= 2,
  });
}

/** Merges a record without an account into an account (Phase 6b); asks for a fresh code first when needed. */
export function useMergePerson() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ from, into }: { from: string; into: string }) =>
      apiSend("POST", `/v1/people/${encodeURIComponent(from)}/merge`, { into }, mergedSchema),
    onSuccess: (_d, { from, into }) => {
      // The merged record is gone; the account holds what it had.
      qc.removeQueries({ queryKey: peopleKeys.detail(from) });
      void qc.invalidateQueries({ queryKey: peopleKeys.detail(into) });
      void qc.invalidateQueries({ queryKey: peopleKeys.lists() });
      void qc.invalidateQueries({ queryKey: peopleKeys.boards() });
      void qc.invalidateQueries({ queryKey: peopleKeys.ofVisits() });
    },
  });
}

/** The Accounts card: every account and the new ones today. Only asked when allowed to look at People. */
export function useAccountCounts(enabled: boolean) {
  return useQuery({ queryKey: peopleKeys.accounts(), queryFn: ({ signal }) => apiGet("/v1/people/accounts", accountCountsSchema, signal), enabled });
}

/** An action on a shopper's account (S8b-4): sign out everywhere, block or unblock their sign in. */
export type AccountAction = "sign-out" | "block" | "unblock";

export function useAccountAction(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (action: AccountAction) =>
      action === "sign-out"
        ? apiSend("POST", `/v1/people/${encodeURIComponent(id)}/sign-out`, undefined, signedOutSchema).then(() => undefined)
        : apiSend("POST", `/v1/people/${encodeURIComponent(id)}/${action}`, undefined, noContent).then(() => undefined),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: peopleKeys.detail(id) });
      void qc.invalidateQueries({ queryKey: peopleKeys.lists() });
    },
  });
}

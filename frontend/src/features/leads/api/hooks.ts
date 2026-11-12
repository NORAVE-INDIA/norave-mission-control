"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiGet, apiSend, noContent } from "@/lib/api/client";

import { leadListSchema, leadSchema, saveResultSchema, searchResultSchema, summarySchema, type LeadPatch, type Place } from "./schemas";

export const leadKeys = {
  all: ["leads"] as const,
  summary: () => [...leadKeys.all, "summary"] as const,
  list: (q: string, status: string, kind: string, page: number, size: number) => [...leadKeys.all, "list", q, status, kind, page, size] as const,
};

export function useLeadsSummary() {
  return useQuery({ queryKey: leadKeys.summary(), queryFn: ({ signal }) => apiGet("/v1/leads/summary", summarySchema, signal) });
}

export function useLeads(q: string, status: string, kind: string, page: number, size: number) {
  const params = new URLSearchParams({ page: String(page), size: String(size) });
  if (q) params.set("q", q);
  if (status) params.set("status", status);
  if (kind) params.set("kind", kind);
  return useQuery({
    queryKey: leadKeys.list(q, status, kind, page, size),
    queryFn: ({ signal }) => apiGet(`/v1/leads?${params}`, leadListSchema, signal),
    placeholderData: (previous) => previous,
  });
}

/** One page of Google Places results for a query. */
export function useSearchPlaces() {
  return useMutation({
    mutationFn: (body: { query: string; page_token?: string }) => apiSend("POST", "/v1/leads/search", body, searchResultSchema, { timeoutMs: 30_000 }),
  });
}

export function useSaveLeads() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { kind: string; places: Place[] }) => apiSend("POST", "/v1/leads", body, saveResultSchema),
    onSettled: () => qc.invalidateQueries({ queryKey: leadKeys.all }),
  });
}

export function useImportLeads() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ file, kind }: { file: File; kind: string }) => {
      const form = new FormData();
      form.append("kind", kind);
      form.append("file", file, file.name);
      return apiSend("POST", "/v1/leads/import", form, saveResultSchema, { timeoutMs: 60_000 });
    },
    onSettled: () => qc.invalidateQueries({ queryKey: leadKeys.all }),
  });
}

export function useUpdateLead(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (patch: LeadPatch) => apiSend("PUT", `/v1/leads/${encodeURIComponent(id)}`, patch, leadSchema),
    onSettled: () => qc.invalidateQueries({ queryKey: leadKeys.all }),
  });
}

export function useDeleteLead() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiSend("DELETE", `/v1/leads/${encodeURIComponent(id)}`, undefined, noContent),
    onSettled: () => qc.invalidateQueries({ queryKey: leadKeys.all }),
  });
}

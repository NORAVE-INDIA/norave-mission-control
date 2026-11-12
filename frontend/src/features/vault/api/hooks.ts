"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiGet, apiSend, noContent } from "@/lib/api/client";

import { vaultKeys } from "./keys";
import { revealSchema, vaultItemSchema, vaultListSchema } from "./schemas";

export type VaultFilters = { q: string; category: string };

export function useVaultList(filters: VaultFilters, enabled: boolean) {
  return useQuery({
    queryKey: vaultKeys.list(filters),
    queryFn: ({ signal }) => {
      const params = new URLSearchParams();
      if (filters.q) params.set("q", filters.q);
      if (filters.category) params.set("category", filters.category);
      const qs = params.toString();
      return apiGet(`/v1/vault${qs ? `?${qs}` : ""}`, vaultListSchema, signal);
    },
    placeholderData: keepPreviousData,
    enabled,
  });
}

export type VaultWrite = { name: string; category: string; value: string; notes?: string | null };

/** Adds an item. The API asks for a fresh 2FA code first. */
export function useCreateVaultItem() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: VaultWrite) => apiSend("POST", "/v1/vault", v, vaultItemSchema),
    onSuccess: () => qc.invalidateQueries({ queryKey: vaultKeys.lists() }),
  });
}

/** Changes an item. Only the fields sent change, a missing value keeps the saved one, and notes: null clears the notes. */
export function useUpdateVaultItem() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: { id: string } & Partial<VaultWrite>) =>
      apiSend("PATCH", `/v1/vault/${encodeURIComponent(id)}`, body, vaultItemSchema),
    onSuccess: () => qc.invalidateQueries({ queryKey: vaultKeys.lists() }),
  });
}

export function useDeleteVaultItem() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiSend("DELETE", `/v1/vault/${encodeURIComponent(id)}`, undefined, noContent),
    onSuccess: () => qc.invalidateQueries({ queryKey: vaultKeys.lists() }),
  });
}

/**
 * Asks for the saved value. Nothing is kept: no cache time, and the caller resets it on close.
 * The answer is for the reveal dialog's own state only. The list refresh after it is only
 * for the "last revealed" line and carries no value.
 */
export function useRevealVaultItem() {
  const qc = useQueryClient();
  return useMutation({
    gcTime: 0,
    mutationFn: (id: string) => apiSend("POST", `/v1/vault/${encodeURIComponent(id)}/reveal`, undefined, revealSchema),
    onSuccess: () => qc.invalidateQueries({ queryKey: vaultKeys.lists() }),
  });
}

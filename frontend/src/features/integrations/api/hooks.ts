"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiGet, apiSend } from "@/lib/api/client";

import { integrationKeys } from "./keys";
import { integrationListSchema, integrationSchema, testResultSchema } from "./schemas";

export function useIntegrations(enabled: boolean) {
  return useQuery({
    queryKey: integrationKeys.list(),
    queryFn: ({ signal }) => apiGet("/v1/integrations", integrationListSchema, signal),
    enabled,
  });
}

/** Saves the settings. An empty string keeps what is saved. The API asks for a fresh 2FA code first. */
export function useSaveIntegration(key: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (fields: Record<string, string>) => apiSend("PUT", `/v1/integrations/${encodeURIComponent(key)}`, { fields }, integrationSchema),
    onSuccess: () => qc.invalidateQueries({ queryKey: integrationKeys.all }),
  });
}

/** Checks the saved settings with the service itself, and the API records when and how it went. */
export function useTestIntegration(key: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiSend("POST", `/v1/integrations/${encodeURIComponent(key)}/test`, undefined, testResultSchema, { timeoutMs: 20_000 }),
    onSettled: () => qc.invalidateQueries({ queryKey: integrationKeys.all }),
  });
}

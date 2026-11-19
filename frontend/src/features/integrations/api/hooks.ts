"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiGet, apiSend } from "@/lib/api/client";

import { integrationKeys } from "./keys";
import { integrationListSchema, integrationSchema, paymentsSchema, testResultSchema, type PaymentsEngine } from "./schemas";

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

/** The payments switch. Integrations are all invalidated after a key save, so this rereads too. */
export function usePayments(enabled: boolean) {
  return useQuery({
    queryKey: integrationKeys.payments(),
    queryFn: ({ signal }) => apiGet("/v1/integrations/razorpay/payments", paymentsSchema, signal),
    enabled,
  });
}

/** Moves the switch. The API asks for a fresh 2FA code first, and only the owner may choose real payments. */
export function useSwitchPayments() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (engine: PaymentsEngine) => apiSend("PUT", "/v1/integrations/razorpay/payments", { engine }, paymentsSchema),
    onSuccess: (data) => qc.setQueryData(integrationKeys.payments(), data),
    onSettled: () => qc.invalidateQueries({ queryKey: integrationKeys.payments() }),
  });
}

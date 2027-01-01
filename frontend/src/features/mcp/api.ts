"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { ApiError, apiGet, apiSend } from "@/lib/api/client";

/** Mission Control by MCP (Phase 18): the Connect page and Connected apps. */
export const mcpKeys = {
  all: ["mcp"] as const,
  connect: (query: string) => [...mcpKeys.all, "connect", query] as const,
  apps: (everyone: boolean) => [...mcpKeys.all, "apps", everyone] as const,
  approval: (key: string) => [...mcpKeys.all, "approval", key] as const,
};

export const connectCheckSchema = z.object({
  app: z.string(),
  sends_back_to: z.string(),
  environment: z.string(),
  name: z.string(),
  role: z.string(),
  two_factor_on: z.boolean(),
  look_only: z.array(z.string()),
  look_and_change: z.array(z.string()),
  can_change: z.boolean(),
  never: z.string(),
});
export type ConnectCheck = z.infer<typeof connectCheckSchema>;

const redirectSchema = z.object({ redirect: z.string() });

/** The app's request, exactly as it came in the address, passed on to the server to check. */
export const requestFields = ["response_type", "client_id", "redirect_uri", "code_challenge", "code_challenge_method", "state", "resource", "scope"] as const;

export function requestFrom(params: URLSearchParams): Record<string, string> {
  const out: Record<string, string> = {};
  for (const k of requestFields) out[k] = params.get(k) ?? "";
  return out;
}

export function useConnectCheck(query: string, enabled: boolean) {
  return useQuery({
    queryKey: mcpKeys.connect(query),
    queryFn: ({ signal }) => apiGet(`/v1/mcp/connect?${query}`, connectCheckSchema, signal, { redirectOn401: false }),
    enabled,
    retry: false,
    staleTime: Infinity,
  });
}

export function useApproveConnect() {
  return useMutation({
    mutationFn: (v: Record<string, string | boolean>) => apiSend("POST", "/v1/mcp/connect", v, redirectSchema, { redirectOn401: false }),
  });
}

export function useDenyConnect() {
  return useMutation({
    mutationFn: (v: Record<string, string>) => apiSend("POST", "/v1/mcp/connect/deny", v, redirectSchema, { redirectOn401: false }),
  });
}

export const connectedAppSchema = z.object({
  id: z.string(),
  app: z.string(),
  look_and_change: z.boolean(),
  ask_first: z.boolean(),
  connected_at: z.string(),
  last_used_at: z.string().nullable(),
  person: z.string(),
  yours: z.boolean(),
});
export type ConnectedApp = z.infer<typeof connectedAppSchema>;

const appsSchema = z.object({ items: z.array(connectedAppSchema), can_see_everyone: z.boolean(), can_stop_asking: z.boolean(), address: z.string() });

export function useConnectedApps(everyone: boolean) {
  return useQuery({
    queryKey: mcpKeys.apps(everyone),
    queryFn: ({ signal }) => apiGet(`/v1/mcp/connections${everyone ? "?everyone=1" : ""}`, appsSchema, signal),
  });
}

export function useDisconnectApp() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiSend("DELETE", `/v1/mcp/connections/${encodeURIComponent(id)}`, undefined, z.object({ ok: z.boolean() })),
    onSettled: () => qc.invalidateQueries({ queryKey: [...mcpKeys.all, "apps"] }),
  });
}

/** Whether the person's own app asks before everyday changes. The server asks for a fresh code first. */
export function useSetAskFirst() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, askFirst }: { id: string; askFirst: boolean }) =>
      apiSend("PUT", `/v1/mcp/connections/${encodeURIComponent(id)}/ask-first`, { ask_first: askFirst }, z.object({ ask_first: z.boolean() })),
    onSuccess: () => qc.invalidateQueries({ queryKey: [...mcpKeys.all, "apps"] }),
  });
}

/** Only an app's own address, or a callback on the person's own computer, is ever navigated to. */
export function isAppAddress(to: string): boolean {
  try {
    const u = new URL(to);
    if (u.protocol === "https:") return ["claude.ai", "claude.com", "chatgpt.com"].includes(u.hostname);
    return u.protocol === "http:" && (u.hostname === "localhost" || u.hostname === "127.0.0.1");
  } catch {
    return false;
  }
}

/** The Approve page (F3a): a step an app asked for that needs the person's fresh code. The key goes in the body only. */
export const approvalSchema = z.object({
  action: z.string(),
  app: z.string(),
  asked_at: z.string(),
  expires_at: z.string(),
  state: z.enum(["waiting", "approved", "done", "expired"]),
  environment: z.string(),
  two_factor_on: z.boolean(),
});
export type Approval = z.infer<typeof approvalSchema>;

export function useApprovalCheck(key: string, enabled: boolean) {
  return useQuery({
    queryKey: mcpKeys.approval(key),
    queryFn: () => apiSend("POST", "/v1/mcp/approvals/check", { key }, approvalSchema, { redirectOn401: false }),
    enabled,
    retry: false,
    staleTime: Infinity,
  });
}

const decidedSchema = z.object({ app: z.string(), approved: z.boolean() });

export function useDecideApproval(yes: boolean) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (key: string) => apiSend("POST", `/v1/mcp/approvals/${yes ? "approve" : "cancel"}`, { key }, decidedSchema, { redirectOn401: false }),
    // It closed meanwhile (another tab, or its time ran out): read it again, so the page shows it closed.
    onError: (e, key) => {
      if (e instanceof ApiError && e.status === 404) void qc.invalidateQueries({ queryKey: mcpKeys.approval(key) });
    },
  });
}

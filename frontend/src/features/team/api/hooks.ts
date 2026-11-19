"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import type { Role } from "@/features/auth/api/schemas";
import { apiGet, apiSend, noContent } from "@/lib/api/client";

import { teamKeys } from "./keys";
import { inviteCreatedSchema, inviteRenewedSchema, memberSchema, teamListSchema } from "./schemas";

export function useTeam(enabled: boolean) {
  return useQuery({
    queryKey: teamKeys.list(),
    queryFn: ({ signal }) => apiGet("/v1/team", teamListSchema, signal),
    enabled,
  });
}

export function useInviteMember() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { email: string; full_name: string; role: Role }) => apiSend("POST", "/v1/team/invites", v, inviteCreatedSchema),
    onSuccess: () => qc.invalidateQueries({ queryKey: teamKeys.lists() }),
  });
}

export function useRenewInvite() {
  return useMutation({
    mutationFn: (id: string) => apiSend("POST", `/v1/team/${encodeURIComponent(id)}/invite`, undefined, inviteRenewedSchema),
  });
}

/** Emails a member a link to choose a new password. The link never comes back here; the API asks for a fresh 2FA code. */
export function useSendPasswordReset() {
  return useMutation({
    mutationFn: (id: string) => apiSend("POST", `/v1/team/${encodeURIComponent(id)}/password-reset`, undefined, noContent),
  });
}

/** Sets a member's new password directly. Nothing comes back; the API asks for a fresh 2FA code first. */
export function useSetMemberPassword() {
  return useMutation({
    mutationFn: ({ id, password }: { id: string; password: string }) => apiSend("PUT", `/v1/team/${encodeURIComponent(id)}/password`, { password }, noContent),
  });
}

/** Changes a role or disables or enables a member. The API asks for a fresh 2FA code first. */
export function useUpdateMember() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: { id: string; role?: Role; status?: "active" | "disabled" }) =>
      apiSend("PATCH", `/v1/team/${encodeURIComponent(id)}`, body, memberSchema),
    onSuccess: () => qc.invalidateQueries({ queryKey: teamKeys.lists() }),
  });
}

/** Deletes a disabled member for good. The owner's password goes with it; the API also asks for a fresh 2FA code. */
export function useDeleteMember() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, password }: { id: string; password: string }) => apiSend("DELETE", `/v1/team/${encodeURIComponent(id)}`, { password }, noContent),
    onSuccess: () => qc.invalidateQueries({ queryKey: teamKeys.lists() }),
  });
}

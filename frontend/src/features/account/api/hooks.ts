import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { authKeys } from "@/features/auth/api/keys";
import type { SessionBody } from "@/features/auth/api/schemas";
import { uploadTicketSchema } from "@/features/media/api/schemas";
import { putFile } from "@/features/media/lib/put-file";
import { ApiError, apiGet, apiSend, apiUrl, noContent } from "@/lib/api/client";

import { avatarSchema, orderAlertsSchema } from "./schemas";

/** Shows the new picture everywhere at once (menu, account page), then checks with the server. */
function showAvatar(qc: QueryClient, avatarUrl: string | null) {
  qc.setQueryData<SessionBody>(authKeys.session(), (old) => (old ? { ...old, user: { ...old.user, avatar_url: avatarUrl } } : old));
  void qc.invalidateQueries({ queryKey: authKeys.session() });
}

/** Uploads a cropped picture (already small, made in the browser) and makes it the profile picture. */
export function useSaveAvatar() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (picture: Blob) => {
      const ticket = await apiSend("POST", "/v1/account/avatar/uploads", { content_type: picture.type, size_bytes: picture.size }, uploadTicketSchema);
      await putFile({ url: ticket.upload_url, headers: ticket.headers, file: picture, onProgress: () => {}, signal: new AbortController().signal });
      return apiSend("PUT", "/v1/account/avatar", { upload_id: ticket.id }, avatarSchema);
    },
    onSuccess: (out) => showAvatar(qc, out.avatar_url),
  });
}

export function useRemoveAvatar() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiSend("DELETE", "/v1/account/avatar", undefined, noContent),
    onSuccess: () => showAvatar(qc, null),
  });
}

/** The current picture as a file, read through the API so it can be cropped again. */
export async function fetchAvatarBlob(signal?: AbortSignal): Promise<Blob> {
  let res: Response;
  try {
    res = await fetch(apiUrl("/v1/account/avatar/image"), { credentials: "include", signal });
  } catch {
    throw new ApiError(0, "UNREACHABLE", "Mission Control's server could not be reached.");
  }
  if (!res.ok) throw new ApiError(res.status, "AVATAR_UNAVAILABLE", "Your current picture could not be opened. Choose a photo instead.");
  return res.blob();
}

/** Plain words for a failed save, from the server or the upload. */
export function avatarError(e: unknown): string {
  return e instanceof Error && e.message ? e.message : "The picture could not be saved. Please try again.";
}

const orderAlertsKey = ["account", "order-alerts"] as const;

/** Your own new order alert switch. */
export function useOrderAlerts(enabled: boolean) {
  return useQuery({ queryKey: orderAlertsKey, queryFn: ({ signal }) => apiGet("/v1/account/order-alerts", orderAlertsSchema, signal), enabled });
}

/** Switches your order alerts, showing the new state at once. */
export function useSetOrderAlerts() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (on: boolean) => apiSend("PUT", "/v1/account/order-alerts", { on }, orderAlertsSchema),
    onSuccess: (out) => qc.setQueryData(orderAlertsKey, out),
  });
}

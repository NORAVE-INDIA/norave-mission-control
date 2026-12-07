"use client";

import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { z } from "zod";

import type { StepUpPayload } from "@/components/shared/step-up-dialog";
import { ApiError, apiGet, apiSend, hardNavigate, noContent, setCsrfToken } from "@/lib/api/client";
import { env } from "@/lib/env";

import { markCodeAccepted } from "../lib/code-clock";
import { createPasskey, getPasskey, usePasskeyDevice } from "../lib/passkey";
import { authKeys } from "./keys";
import {
  resetInfoSchema,
  forgotSentSchema,
  enrolSchema,
  authConfigSchema,
  deviceSessionsSchema,
  acceptInviteSchema,
  inviteDoneSchema,
  inviteInfoSchema,
  inviteSkippedSchema,
  loginResponseSchema,
  passkeyOptionsSchema,
  passkeySchema,
  passkeySignInSchema,
  passkeysSchema,
  passwordChangedSchema,
  recoveryCodesSchema,
  revokedSchema,
  sessionSchema,
  stepUpSchema,
  type SessionBody,
} from "./schemas";

/** Who is signed in. A 401 here means signed out, so it never redirects by itself. */
export async function sessionQueryFn({ signal }: { signal?: AbortSignal }) {
  const session = await apiGet("/v1/auth/session", sessionSchema, signal, { redirectOn401: false });
  setCsrfToken(session.csrf_token);
  return session;
}

/** Keeps the cached session and the CSRF token in step. */
function cacheSession(qc: QueryClient, session: SessionBody) {
  setCsrfToken(session.csrf_token);
  qc.setQueryData(authKeys.session(), session);
}

export function useLogin() {
  return useMutation({
    mutationFn: (v: { email: string; password: string; turnstile_token: string }) =>
      apiSend("POST", "/v1/auth/login", v, loginResponseSchema, { redirectOn401: false }),
  });
}

export function useLogin2fa() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { code: string } | { recovery_code: string }) =>
      apiSend("POST", "/v1/auth/login/2fa", v, sessionSchema, { redirectOn401: false }),
    onSuccess: (session) => {
      markCodeAccepted();
      cacheSession(qc, session);
    },
  });
}

/** Signs out, forgets everything cached for this person and goes to the sign in page. */
export function useSignOut() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiSend("POST", "/v1/auth/logout", undefined, noContent, { redirectOn401: false }),
    onSuccess: () => leave(qc),
    // Already signed out is fine. Any other failure keeps the person here so they can try again.
    onError: (e) => {
      if (e instanceof ApiError && e.status === 401 && e.code === "UNAUTHENTICATED") leave(qc);
    },
  });
}

function leave(qc: QueryClient) {
  setCsrfToken(null);
  qc.clear();
  hardNavigate("/login");
}

export function useInviteInfo(token: string) {
  return useQuery({
    queryKey: authKeys.invite(token),
    queryFn: ({ signal }) => apiGet(`/v1/auth/invites/${encodeURIComponent(token)}`, inviteInfoSchema, signal, { redirectOn401: false }),
    retry: false,
    staleTime: Infinity,
  });
}

export function useAcceptInvite(token: string) {
  return useMutation({
    mutationFn: (v: { password: string }) =>
      apiSend("POST", `/v1/auth/invites/${encodeURIComponent(token)}/accept`, v, acceptInviteSchema, { redirectOn401: false }),
  });
}

export function useFinishInvite(token: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { code: string }) =>
      apiSend("POST", `/v1/auth/invites/${encodeURIComponent(token)}/2fa`, v, inviteDoneSchema, { redirectOn401: false }),
    onSuccess: (done) => {
      markCodeAccepted();
      cacheSession(qc, done.session);
    },
  });
}

/** Joins without an authenticator, after the person confirmed it. Needs the challenge cookie from choosing the password. */
export function useSkipInviteCode(token: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiSend("POST", `/v1/auth/invites/${encodeURIComponent(token)}/skip-code`, {}, inviteSkippedSchema, { redirectOn401: false }),
    onSuccess: (done) => cacheSession(qc, done.session),
  });
}

/**
 * Gets a fresh question from `path`/options and answers it with a passkey on this device. The device is asked after a
 * request, not in the tap itself: Safari dropped its need for a tap with iOS 17.4 and macOS 14.4, and Chrome never had it.
 */
async function answerWithPasskey(path: string) {
  const options = await apiSend("POST", `${path}/options`, undefined, passkeyOptionsSchema, { redirectOn401: false });
  return { credential: await getPasskey(options) };
}

/** Signs in with a passkey alone: Face ID stands in for the password and the code. */
export function usePasskeySignIn() {
  return useMutation({
    mutationFn: async () =>
      apiSend("POST", "/v1/auth/passkey/sign-in", await answerWithPasskey("/v1/auth/passkey/sign-in"), passkeySignInSchema, { redirectOn401: false }),
  });
}

/** Confirms it is you with a fresh 2FA code, a recovery code, your password, or a passkey. Used by the step up dialog. */
export function useStepUp() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (v: StepUpPayload) =>
      "passkey" in v
        ? apiSend("POST", "/v1/auth/step-up/passkey", await answerWithPasskey("/v1/auth/step-up/passkey"), stepUpSchema, { redirectOn401: false })
        : apiSend("POST", "/v1/auth/step-up", v, stepUpSchema, { redirectOn401: false }),
    onSuccess: (out, v) => {
      if (!("passkey" in v)) markCodeAccepted();
      qc.setQueryData<SessionBody>(authKeys.session(), (old) => (old ? { ...old, step_up_until: out.step_up_until } : old));
    },
  });
}

export function usePasskeys(enabled = true) {
  return useQuery({
    queryKey: authKeys.passkeys(),
    queryFn: ({ signal }) => apiGet("/v1/auth/passkeys", passkeysSchema, signal),
    enabled,
  });
}

/**
 * What to call the passkey button here ("Face ID") when this browser can use passkeys and the person has added one;
 * otherwise null. Signed in pages only. The list is read up front, so the confirm dialog opens with the button already
 * in place rather than moving the code boxes under the person's thumb.
 */
export function usePasskeyChoice(): string | null {
  const device = usePasskeyDevice();
  const keys = usePasskeys(!!device?.supported);
  return device?.supported && (keys.data?.items.length ?? 0) > 0 ? device.word : null;
}

/** Adds a passkey on this device. The server asks for a fresh code first (the step up dialog), then the device asks for Face ID. */
export function useAddPasskey() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (name: string) => {
      const options = await apiSend("POST", "/v1/auth/passkeys/options", undefined, passkeyOptionsSchema);
      const credential = await createPasskey(options);
      return apiSend("POST", "/v1/auth/passkeys", { name, credential }, passkeySchema);
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: authKeys.passkeys() }),
  });
}

export function useRemovePasskey() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiSend("DELETE", `/v1/auth/passkeys/${encodeURIComponent(id)}`, undefined, noContent),
    // Also after a refusal: a passkey already removed in another tab leaves the list.
    onSettled: () => qc.invalidateQueries({ queryKey: authKeys.passkeys() }),
  });
}

const pinsSchema = z.object({ pins: z.array(z.string()) });

/**
 * Saves the person's pinned menu items (Pinned pages) with the list the menu last had from the server (`was`), so a
 * save from a tab that read an older list is refused rather than undoing another tab. Saves run one at a time, so fast
 * clicks land in order; the menu shows the latest choice meanwhile (`variables`). A refused or failed save reads the
 * session again, which puts the menu back to what is saved.
 */
export function useSavePins(onFail?: (e: Error) => void) {
  const qc = useQueryClient();
  return useMutation({
    scope: { id: "nav-pins" },
    mutationFn: async ({ pins }: { pins: string[] }) => {
      // A focus refresh landing now would hold the old list; it is fetched again after.
      await qc.cancelQueries({ queryKey: authKeys.session() });
      const was = qc.getQueryData<SessionBody>(authKeys.session())?.pins ?? [];
      return apiSend("PUT", "/v1/auth/pins", { pins, was }, pinsSchema);
    },
    onSuccess: async (out) => {
      await qc.cancelQueries({ queryKey: authKeys.session() });
      qc.setQueryData<SessionBody>(authKeys.session(), (old) => (old ? { ...old, pins: out.pins } : old));
    },
    // Here rather than per click, so every failed save is said, not only the last one.
    onError: (e) => {
      onFail?.(e);
      void qc.invalidateQueries({ queryKey: authKeys.session() });
    },
  });
}

export function useDeviceSessions() {
  return useQuery({
    queryKey: authKeys.devices(),
    queryFn: ({ signal }) => apiGet("/v1/auth/sessions", deviceSessionsSchema, signal),
  });
}

export function useRevokeDevice() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => apiSend("DELETE", `/v1/auth/sessions/${encodeURIComponent(id)}`, undefined, noContent),
    onSuccess: () => qc.invalidateQueries({ queryKey: authKeys.devices() }),
  });
}

export function useRevokeOtherDevices() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiSend("POST", "/v1/auth/sessions/revoke-others", undefined, revokedSchema),
    onSuccess: () => qc.invalidateQueries({ queryKey: authKeys.devices() }),
  });
}

/** Keeps the cached session's login code switch in step after it changes. */
function setLoginCode(qc: QueryClient, on: boolean) {
  qc.setQueryData<SessionBody>(authKeys.session(), (old) => (old ? { ...old, user: { ...old.user, two_factor: on } } : old));
}

/** Turns the login code off; the fresh code asked for by the confirm dialog confirms it. */
export function useLoginCodeOff() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiSend("POST", "/v1/auth/login-code/off", {}, noContent, { redirectOn401: false }),
    onSuccess: () => setLoginCode(qc, false),
  });
}

/** Starts turning the login code on: a new authenticator to scan. */
export function useLoginCodeSetup() {
  return useMutation({
    mutationFn: () => apiSend("POST", "/v1/auth/login-code/setup", undefined, enrolSchema),
  });
}

/** Finishes turning the login code on with the first code from the new app. Answers with new backup codes. */
export function useLoginCodeOn() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { code: string }) => apiSend("POST", "/v1/auth/login-code/on", v, recoveryCodesSchema, { redirectOn401: false }),
    onSuccess: () => {
      markCodeAccepted();
      setLoginCode(qc, true);
    },
  });
}

/** Asks for a link to choose a new password. The answer is the same whether or not the email is on the team. */
export function useForgotPassword() {
  return useMutation({
    mutationFn: (v: { email: string; turnstile_token: string }) => apiSend("POST", "/v1/auth/password/forgot", v, forgotSentSchema, { redirectOn401: false }),
  });
}

/** Whose password an emailed reset link changes; a 404 means the link cannot be used. */
export function useResetInfo(token: string) {
  return useQuery({
    queryKey: authKeys.reset(token),
    queryFn: ({ signal }) => apiGet(`/v1/auth/password/reset/${encodeURIComponent(token)}`, resetInfoSchema, signal, { redirectOn401: false }),
    retry: false,
    staleTime: Infinity,
  });
}

/** Saves the new password from an emailed link. */
export function useResetPassword(token: string) {
  return useMutation({
    mutationFn: (v: { password: string }) => apiSend("POST", `/v1/auth/password/reset/${encodeURIComponent(token)}`, v, noContent, { redirectOn401: false }),
  });
}

/** Changes your own password. The current one confirms it is you, and every other device is signed out. */
export function useChangePassword() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { current_password: string; new_password: string }) =>
      apiSend("POST", "/v1/auth/password/change", v, passwordChangedSchema, { redirectOn401: false }),
    onSuccess: () => qc.invalidateQueries({ queryKey: authKeys.devices() }),
  });
}

export function useRenewRecoveryCodes() {
  return useMutation({
    mutationFn: () => apiSend("POST", "/v1/auth/recovery-codes", undefined, recoveryCodesSchema),
  });
}

/** How long the sign in page waits for the server's site key before using the built in one. */
const SITE_KEY_WAIT_MS = 1500;

/**
 * The Cloudflare site key for the sign in check. The server's key (the one saved in the Vault) wins.
 * While it loads, or if it cannot be read, the key built into this site is used, so sign in is never blocked.
 */
export function useTurnstileSiteKey(): { siteKey: string; ready: boolean } {
  const config = useQuery({
    queryKey: authKeys.config(),
    queryFn: ({ signal }) => apiGet("/v1/auth/config", authConfigSchema, signal, { redirectOn401: false }),
    retry: false,
    staleTime: 5 * 60_000,
  });
  const [waited, setWaited] = useState(false);
  useEffect(() => {
    const t = setTimeout(() => setWaited(true), SITE_KEY_WAIT_MS);
    return () => clearTimeout(t);
  }, []);
  return {
    siteKey: config.data?.turnstile_site_key ?? env.NEXT_PUBLIC_TURNSTILE_SITE_KEY,
    ready: !config.isPending || waited,
  };
}

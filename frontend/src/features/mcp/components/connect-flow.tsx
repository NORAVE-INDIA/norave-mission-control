"use client";

import { useQuery } from "@tanstack/react-query";
import { Eye, PencilLine, PlugZap, X } from "lucide-react";
import { AnimatePresence, motion, useAnimationControls, useReducedMotion } from "motion/react";
import { useSearchParams } from "next/navigation";
import { useEffect, useId, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { CodeInput } from "@/components/shared/code-input";
import { PasswordInput } from "@/components/shared/password-input";
import { Button } from "@/components/ui/button";
import { ApiError, apiSend, hardNavigate, loginUrl, noContent, setCsrfToken } from "@/lib/api/client";
import { duration, ease } from "@/lib/motion";

import { sessionQueryFn, useStepUp } from "../../auth/api/hooks";
import { authKeys } from "../../auth/api/keys";
import { AuthCardSkeleton } from "../../auth/components/auth-card-skeleton";
import { signInMessage } from "../../auth/lib/messages";
import { type ConnectCheck, isAppAddress, requestFrom, useApproveConnect, useConnectCheck, useDenyConnect } from "../api";
import { ConnectLink, type LinkState } from "./connect-link";

type Kind = "look" | "change";

const ROLE_WORDS: Record<string, string> = { owner: "Owner", admin: "Admin", editor: "Editor", operations: "Operations", finance: "Finance", viewer: "Viewer" };

/** Goes to the app's own address the server checked; anything else is never followed. */
function goBack(to: string) {
  if (isAppAddress(to)) window.location.assign(to);
}

/**
 * The Connect page (Phase 18): an app such as Claude Code asks to use Mission Control as the signed in person. It
 * shows nothing until the server confirms the request is real, then the app, the environment, the account, Look only
 * or Look and change, what that allows, and a fresh code to connect.
 */
export function ConnectFlow() {
  const params = useSearchParams();
  const query = params.toString();
  const here = `/connect?${query}`;
  const session = useQuery({ queryKey: authKeys.session(), queryFn: sessionQueryFn, retry: false });
  const signedOut = session.error instanceof ApiError && session.error.status === 401;

  useEffect(() => {
    if (signedOut) hardNavigate(loginUrl(here));
  }, [signedOut, here]);

  const check = useConnectCheck(query, session.isSuccess);
  if (session.isPending || signedOut || (session.isSuccess && check.isPending)) return <AuthCardSkeleton />;
  if (session.isError || check.isError || !check.data) {
    const msg = check.error instanceof ApiError && check.error.status === 400 ? check.error.message : "Mission Control could not read this request just now. Try again from the app.";
    return <NotReal message={msg} />;
  }
  return <ConnectCard info={check.data} request={requestFrom(params)} here={here} />;
}

function NotReal({ message }: { message: string }) {
  return (
    <div className="flex flex-col gap-4 text-center">
      <h1 className="font-display text-2xl text-foreground">This request cannot connect</h1>
      <p className="text-sm text-muted-foreground">{message}</p>
      <p className="text-sm text-muted-foreground">You can close this tab.</p>
    </div>
  );
}

/** The card's parts arrive one after another (Motion, 50ms apart); reduced motion fades only. */
const STAGGER = { show: { transition: { staggerChildren: 0.05, delayChildren: 0.15 } } };

function Part({ children, className }: { children: React.ReactNode; className?: string }) {
  const reduce = useReducedMotion();
  return (
    <motion.div
      variants={{ hidden: reduce ? { opacity: 0 } : { opacity: 0, y: 8 }, show: { opacity: 1, y: 0, transition: { duration: duration.base, ease } } }}
      className={className}
    >
      {children}
    </motion.div>
  );
}

function ConnectCard({ info, request, here }: { info: ConnectCheck; request: Record<string, string>; here: string }) {
  const [kind, setKind] = useState<Kind>("look");
  const [failures, setFailures] = useState(0);
  const [password, setPassword] = useState("");
  const [connected, setConnected] = useState(false);
  const stepUp = useStepUp();
  const approve = useApproveConnect();
  const deny = useDenyConnect();
  const errorId = useId();
  const shake = useAnimationControls();
  const reduce = useReducedMotion();
  const busy = stepUp.isPending || approve.isPending || approve.isSuccess || deny.isPending || deny.isSuccess;
  const production = info.environment === "Production";
  const link: LinkState = connected ? "done" : busy && !deny.isPending && !deny.isSuccess ? "connecting" : "idle";

  // A wrong code or password: a calm shake of the field (from the OTP card on 21st.dev), never on reduced motion.
  useEffect(() => {
    if (failures > 0 && !reduce) void shake.start({ x: [0, -8, 8, -6, 6, -3, 3, 0], transition: { duration: 0.42, ease: "easeInOut" } });
  }, [failures, reduce, shake]);

  const cancel = () => {
    if (busy) return;
    deny.mutate(request, { onSuccess: (out) => goBack(out.redirect) });
  };

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") cancel();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  // The person confirms themselves with a fresh code, or with their password when they have no login code.
  const confirm = (proof: { code: string } | { password: string }) => {
    if (busy) return;
    stepUp.mutate(proof, {
      onSuccess: () =>
        approve.mutate(
          { ...request, can_change: kind === "change" },
          {
            onSuccess: (out) => {
              setConnected(true);
              window.setTimeout(() => goBack(out.redirect), reduce ? 0 : 700);
            },
            onError: () => setFailures((n) => n + 1),
          },
        ),
      onError: () => setFailures((n) => n + 1),
    });
  };

  const switchAccount = async () => {
    try {
      await apiSend("POST", "/v1/auth/logout", undefined, noContent, { redirectOn401: false });
    } catch {
      // Already signed out is fine: the sign in page comes next either way.
    }
    setCsrfToken(null);
    hardNavigate(loginUrl(here));
  };

  const failure = stepUp.error ?? approve.error ?? deny.error;
  const error = failure ? signInMessage(failure) : null;
  const lines = kind === "change" ? info.look_and_change : info.look_only;

  return (
    <motion.div initial="hidden" animate="show" variants={STAGGER} className="flex flex-col gap-6">
      <Part className="flex flex-col items-center gap-4 text-center">
        <ConnectLink app={info.app} state={link} />
        <div className="flex flex-col items-center gap-1.5">
          <p className="text-[0.7rem] tracking-[0.25em] text-muted-foreground uppercase">Connect an app</p>
          <h1 className="font-display text-2xl text-balance text-foreground">{info.app} wants to connect to Mission Control</h1>
          <p className={production ? "border-b border-foreground pb-0.5 text-sm font-medium text-foreground" : "text-sm text-muted-foreground"}>{info.environment}</p>
        </div>
      </Part>

      <Part className="flex items-center justify-between gap-3 border-y border-border py-3 text-sm">
        <div className="min-w-0">
          <p className="truncate text-foreground">{info.name}</p>
          <p className="text-muted-foreground">{ROLE_WORDS[info.role] ?? info.role}</p>
        </div>
        <Button type="button" variant="link" className="h-11 px-0 text-sm sm:h-9" disabled={busy || connected} onClick={() => void switchAccount()}>
          Not you? Switch account
        </Button>
      </Part>

      <Part className="flex flex-col gap-2">
        <ChoiceToggle<Kind>
          label="What the app may do"
          value={kind}
          onChange={setKind}
          disabled={busy || connected}
          options={[
            { value: "look", label: "Look only", description: "Reads, never changes", icon: Eye },
            { value: "change", label: "Look and change", description: "Asks you before changes", icon: PencilLine, disabled: !info.can_change },
          ]}
        />
        {!info.can_change ? <p className="text-xs text-muted-foreground">Your role only looks, so this app can only look.</p> : null}
      </Part>

      <Part className="flex flex-col gap-2 text-sm">
        <p className="text-[0.7rem] tracking-[0.25em] text-muted-foreground uppercase">This app may</p>
        <AnimatePresence mode="wait" initial={false}>
          <motion.ul
            key={kind}
            initial={reduce ? { opacity: 0 } : { opacity: 0, y: 4 }}
            animate={{ opacity: 1, y: 0 }}
            exit={reduce ? { opacity: 0 } : { opacity: 0, y: -4 }}
            transition={{ duration: duration.fast, ease }}
            className="flex flex-col gap-1 text-foreground"
          >
            {lines.map((l) => (
              <li key={l}>{l}</li>
            ))}
          </motion.ul>
        </AnimatePresence>
        <p className="text-muted-foreground">{info.never}</p>
        <p className="text-muted-foreground">Sends you back to {info.sends_back_to}.</p>
      </Part>

      <Part>
        <AnimatePresence mode="wait" initial={false}>
          {connected ? (
            <motion.p
              key="done"
              initial={reduce ? { opacity: 0 } : { opacity: 0, y: 6 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: duration.base, ease }}
              role="status"
              className="text-center text-sm text-foreground"
            >
              Connected. Sending you back to {info.sends_back_to}.
            </motion.p>
          ) : (
            <motion.div key="ask" exit={{ opacity: 0 }} transition={{ duration: duration.fast }} className="flex flex-col gap-3">
              <motion.div animate={shake}>
                {info.two_factor_on ? (
                  <CodeInput key={failures} label="Your code to connect" disabled={busy} invalid={!!error} describedBy={error ? errorId : undefined} onComplete={(code) => confirm({ code })} />
                ) : (
                  <form
                    noValidate
                    className="flex flex-col gap-3"
                    onSubmit={(e) => {
                      e.preventDefault();
                      if (password) confirm({ password });
                    }}
                  >
                    <label className="text-sm text-foreground" htmlFor={`${errorId}-pw`}>
                      Your password
                    </label>
                    <PasswordInput
                      id={`${errorId}-pw`}
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      disabled={busy}
                      autoComplete="current-password"
                      aria-invalid={!!error}
                      aria-describedby={error ? errorId : undefined}
                      className="h-11"
                    />
                    <Button type="submit" className="h-11 w-full" disabled={busy || !password}>
                      <PlugZap aria-hidden strokeWidth={1.5} />
                      {busy ? "Connecting" : "Connect"}
                    </Button>
                  </form>
                )}
              </motion.div>
              <p aria-live="polite" className="min-h-5 text-center text-sm text-muted-foreground">
                {busy ? "Connecting" : info.two_factor_on ? "Enter the code from your authenticator app to connect." : "You have no login code, so your password confirms it is you."}
              </p>
              {error ? (
                <p id={errorId} role="alert" className="text-center text-sm text-danger">
                  {error}
                </p>
              ) : null}
            </motion.div>
          )}
        </AnimatePresence>
      </Part>

      <Part>
        <Button type="button" variant="outline" className="h-11 w-full" disabled={busy || connected} onClick={cancel}>
          <X aria-hidden strokeWidth={1.5} />
          {deny.isPending || deny.isSuccess ? "Cancelling" : "Cancel"}
        </Button>
      </Part>
    </motion.div>
  );
}

"use client";

import { useQuery } from "@tanstack/react-query";
import { Eye, PencilLine } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useId, useState } from "react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { CodeInput } from "@/components/shared/code-input";
import { Button } from "@/components/ui/button";
import { ApiError, apiSend, hardNavigate, loginUrl, noContent, setCsrfToken } from "@/lib/api/client";

import { sessionQueryFn, useStepUp } from "../../auth/api/hooks";
import { authKeys } from "../../auth/api/keys";
import { AuthCardSkeleton } from "../../auth/components/auth-card-skeleton";
import { signInMessage } from "../../auth/lib/messages";
import { type ConnectCheck, isAppAddress, requestFrom, useApproveConnect, useConnectCheck, useDenyConnect } from "../api";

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

function ConnectCard({ info, request, here }: { info: ConnectCheck; request: Record<string, string>; here: string }) {
  const [kind, setKind] = useState<Kind>("look");
  const [failures, setFailures] = useState(0);
  const stepUp = useStepUp();
  const approve = useApproveConnect();
  const deny = useDenyConnect();
  const errorId = useId();
  const busy = stepUp.isPending || approve.isPending || approve.isSuccess || deny.isPending || deny.isSuccess;
  const production = info.environment === "Production";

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

  const connect = (code: string) => {
    if (busy) return;
    stepUp.mutate(
      { code },
      {
        onSuccess: () =>
          approve.mutate({ ...request, can_change: kind === "change" }, { onSuccess: (out) => goBack(out.redirect), onError: () => setFailures((n) => n + 1) }),
        onError: () => setFailures((n) => n + 1),
      },
    );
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
    <div className="flex flex-col gap-6">
      <div className="flex flex-col items-center gap-1.5 text-center">
        <p className="text-[0.7rem] tracking-[0.25em] text-muted-foreground uppercase">Connect an app</p>
        <h1 className="font-display text-2xl text-balance text-foreground">{info.app} wants to connect to Mission Control</h1>
        <p className={production ? "border-b border-foreground pb-0.5 text-sm font-medium text-foreground" : "text-sm text-muted-foreground"}>{info.environment}</p>
      </div>

      <div className="flex items-center justify-between gap-3 border-y border-border py-3 text-sm">
        <div className="min-w-0">
          <p className="truncate text-foreground">{info.name}</p>
          <p className="text-muted-foreground">{ROLE_WORDS[info.role] ?? info.role}</p>
        </div>
        <Button type="button" variant="link" className="h-11 px-0 text-sm sm:h-9" disabled={busy} onClick={() => void switchAccount()}>
          Not you? Switch account
        </Button>
      </div>

      <div className="flex flex-col gap-2">
        <ChoiceToggle<Kind>
          label="What the app may do"
          value={kind}
          onChange={setKind}
          disabled={busy}
          options={[
            { value: "look", label: "Look only", description: "Reads, never changes", icon: Eye },
            { value: "change", label: "Look and change", description: "Asks you before changes", icon: PencilLine, disabled: !info.can_change },
          ]}
        />
        {!info.can_change ? <p className="text-xs text-muted-foreground">Your role only looks, so this app can only look.</p> : null}
      </div>

      <div className="flex flex-col gap-2 text-sm">
        <p className="text-[0.7rem] tracking-[0.25em] text-muted-foreground uppercase">This app may</p>
        <ul className="flex flex-col gap-1 text-foreground">
          {lines.map((l) => (
            <li key={l}>{l}</li>
          ))}
        </ul>
        <p className="text-muted-foreground">{info.never}</p>
        <p className="text-muted-foreground">Sends you back to {info.sends_back_to}.</p>
      </div>

      {info.two_factor_on ? (
        <div className="flex flex-col gap-3">
          <CodeInput key={failures} label="Your code to connect" disabled={busy} invalid={!!error} describedBy={error ? errorId : undefined} onComplete={connect} />
          <p aria-live="polite" className="min-h-5 text-center text-sm text-muted-foreground">
            {busy ? "Connecting" : "Enter the code from your authenticator app to connect."}
          </p>
          {error ? (
            <p id={errorId} role="alert" className="text-center text-sm text-danger">
              {error}
            </p>
          ) : null}
        </div>
      ) : (
        <p className="text-sm text-foreground">
          Turn on your login code in{" "}
          <Link href="/account" className="underline underline-offset-4">
            Account
          </Link>{" "}
          to connect an app.
        </p>
      )}

      <Button type="button" variant="outline" className="h-11 w-full" disabled={busy} onClick={cancel}>
        {deny.isPending || deny.isSuccess ? "Cancelling" : "Cancel"}
      </Button>
    </div>
  );
}

"use client";

import { useId, useState } from "react";

import { CodeInput } from "@/components/shared/code-input";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Button } from "@/components/ui/button";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useFinishInvite, useSkipInviteCode } from "../api/hooks";
import type { Enrol } from "../api/schemas";
import { AuthenticatorQr } from "./authenticator-qr";

type Props = { token: string; enrol: Enrol; onBack: () => void; onDone: (codes: string[]) => void; onSkipped: () => void };

/**
 * Step 2 of 3: scan the QR (or type the key) and prove it works with a code. The
 * person may also skip the code after confirming: the password alone then signs them in.
 */
export function InviteScanStep({ token, enrol, onBack, onDone, onSkipped }: Props) {
  const finish = useFinishInvite(token);
  const skip = useSkipInviteCode(token);
  const errorId = useId();
  const [failures, setFailures] = useState(0);
  const [confirmSkip, setConfirmSkip] = useState(false);
  const challengeGone = (e: unknown) => e instanceof ApiError && e.code === "CHALLENGE_EXPIRED";
  const expired = challengeGone(finish.error) || challengeGone(skip.error);
  const busy = finish.isPending || finish.isSuccess || skip.isPending || skip.isSuccess;
  const skipping = skip.isPending || skip.isSuccess;

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col items-center gap-1.5 text-center">
        <p className="tracking-label text-[0.65rem] uppercase text-muted-foreground">Step 2 of 3</p>
        <h1 className="font-display text-2xl text-foreground">Set up your authenticator</h1>
        <p className="text-sm text-muted-foreground">Scan this with an authenticator app such as Google Authenticator, 1Password or Authy, then enter the 6 digit code it shows.</p>
      </div>

      <AuthenticatorQr enrol={enrol} />

      <div className="flex flex-col gap-3">
        <CodeInput
          key={failures}
          autoFocus={failures > 0}
          label="Authentication code"
          disabled={busy}
          invalid={finish.isError}
          describedBy={finish.isError ? errorId : undefined}
          onComplete={(code) =>
            finish.mutate({ code }, { onSuccess: (done) => onDone(done.recovery_codes), onError: () => setFailures((n) => n + 1) })
          }
        />
        <p aria-live="polite" className="min-h-5 text-center text-sm text-muted-foreground">
          {finish.isPending ? "Checking your code" : ""}
        </p>
        {finish.isError ? (
          <p id={errorId} role="alert" className="text-center text-sm text-danger">
            {errorMessage(finish.error)}
          </p>
        ) : null}
        {expired ? (
          <Button type="button" variant="outline" className="h-11 w-full" onClick={onBack}>
            Start again
          </Button>
        ) : (
          <Button type="button" variant="ghost" className="h-11 w-full text-muted-foreground" disabled={busy} onClick={() => setConfirmSkip(true)}>
            Skip for now
          </Button>
        )}
      </div>

      <ConfirmDialog
        open={confirmSkip}
        onOpenChange={(open) => {
          if (!skipping) setConfirmSkip(open);
        }}
        title="Continue without a login code?"
        description="You will sign in with your password alone, so your account is less protected than with a code. You can turn the login code on any time in Account settings."
        confirmLabel="Continue with my password"
        pendingLabel="Setting up your account"
        pending={skipping}
        error={skip.isError && !expired ? errorMessage(skip.error) : null}
        onConfirm={() =>
          skip.mutate(undefined, {
            onSuccess: onSkipped,
            onError: (e) => {
              if (challengeGone(e)) setConfirmSkip(false);
            },
          })
        }
      />
    </div>
  );
}

"use client";

import { useId, useState } from "react";

import { CodeInput } from "@/components/shared/code-input";
import { Button } from "@/components/ui/button";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useFinishInvite } from "../api/hooks";
import type { Enrol } from "../api/schemas";
import { AuthenticatorQr } from "./authenticator-qr";

type Props = { token: string; enrol: Enrol; onBack: () => void; onDone: (codes: string[]) => void };

/** Step 2 of 3: scan the QR (or type the key) and prove it works with a code. */
export function InviteScanStep({ token, enrol, onBack, onDone }: Props) {
  const finish = useFinishInvite(token);
  const errorId = useId();
  const [failures, setFailures] = useState(0);
  const expired = finish.error instanceof ApiError && finish.error.code === "CHALLENGE_EXPIRED";

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-1.5">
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
          disabled={finish.isPending || finish.isSuccess}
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
        ) : null}
      </div>
    </div>
  );
}

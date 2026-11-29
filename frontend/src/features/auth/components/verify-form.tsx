"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useId, useState } from "react";

import { CodeInput } from "@/components/shared/code-input";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError, hardNavigate, safeNext } from "@/lib/api/client";

import { useLogin2fa } from "../api/hooks";
import { signInMessage } from "../lib/messages";

/** Step two of signing in: the six digit code, or one recovery code. */
export function VerifyForm() {
  const next = safeNext(useSearchParams().get("next"));
  const verify = useLogin2fa();
  const errorId = useId();
  const recoveryId = useId();
  const [useRecovery, setUseRecovery] = useState(false);
  const [recovery, setRecovery] = useState("");
  const [failures, setFailures] = useState(0);

  const submit = (payload: { code: string } | { recovery_code: string }) => {
    if (verify.isPending) return;
    verify.mutate(payload, {
      // A full page load, so the app starts clean as the signed in person.
      onSuccess: () => hardNavigate(next),
      onError: () => setFailures((n) => n + 1),
    });
  };

  const expired = verify.error instanceof ApiError && verify.error.code === "CHALLENGE_EXPIRED";
  const error = verify.isError ? signInMessage(verify.error) : null;
  const pending = verify.isPending || verify.isSuccess;

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col items-center gap-1.5 text-center">
        <h1 className="font-display text-2xl text-foreground">{useRecovery ? "Use a recovery code" : "Enter your code"}</h1>
        <p className="text-sm text-muted-foreground">
          {useRecovery ? "Enter one of the recovery codes you saved. Each one works once." : "Open your authenticator app and enter the 6 digit code for NORAVÉ Mission Control."}
        </p>
      </div>

      {useRecovery ? (
        <form
          noValidate
          className="flex flex-col gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            if (recovery.trim()) submit({ recovery_code: recovery.trim() });
          }}
        >
          <FormField id={recoveryId} label="Recovery code" error={error ?? undefined}>
            <Input
              {...fieldProps(recoveryId, error ?? undefined)}
              value={recovery}
              onChange={(e) => setRecovery(e.target.value)}
              disabled={pending}
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              placeholder="xxxxx-xxxxx"
              className="h-11 font-mono text-base"
              autoFocus
            />
          </FormField>
          <Button type="submit" className="h-11 w-full" disabled={pending || !recovery.trim()}>
            {pending ? "Signing in" : "Sign in"}
          </Button>
        </form>
      ) : (
        <div className="flex flex-col gap-3">
          <CodeInput
            key={failures}
            label="Authentication code"
            autoFocus
            disabled={pending}
            invalid={!!error}
            describedBy={error ? errorId : undefined}
            onComplete={(code) => submit({ code })}
          />
          <p aria-live="polite" className="min-h-5 text-center text-sm text-muted-foreground">
            {pending ? "Checking your code" : ""}
          </p>
          {error ? (
            <p id={errorId} role="alert" className="text-center text-sm text-danger">
              {error}
            </p>
          ) : null}
        </div>
      )}

      <div className="flex flex-col items-start gap-1">
        <Button type="button" variant="link" className="h-11 px-0 text-sm text-foreground sm:h-9" disabled={pending} onClick={() => setUseRecovery((v) => !v)}>
          {useRecovery ? "Use my authenticator app instead" : "Use a recovery code instead"}
        </Button>
        <Link
          href={next === "/" ? "/login" : `/login?next=${encodeURIComponent(next)}`}
          className="inline-flex min-h-11 items-center text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-9"
        >
          {expired ? "Sign in again" : "Back to sign in"}
        </Link>
      </div>
    </div>
  );
}

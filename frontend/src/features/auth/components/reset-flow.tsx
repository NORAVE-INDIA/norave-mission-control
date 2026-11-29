"use client";

import Link from "next/link";
import { useId, useState } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { PasswordInput } from "@/components/shared/password-input";
import { Button, buttonVariants } from "@/components/ui/button";
import { ApiError, errorMessage } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useResetInfo, useResetPassword } from "../api/hooks";
import { passwordAcceptable } from "../lib/password-rules";
import { AuthCardSkeleton } from "./auth-card-skeleton";
import { PasswordHints } from "./password-hints";

const LINK = "inline-flex min-h-11 items-center text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-9";

/** A page for a reset link that cannot be used, with the way forward. */
function ResetUnavailable({ text }: { text: string }) {
  return (
    <div className="flex flex-col items-center gap-4 text-center">
      <h1 className="font-display text-2xl text-foreground">This link cannot be used</h1>
      <p className="text-sm text-muted-foreground">{text}</p>
      <Link href="/login/forgot" className={cn(buttonVariants(), "h-11 w-full")}>
        Send me a new link
      </Link>
      <Link href="/login" className={LINK}>
        Back to sign in
      </Link>
    </div>
  );
}

/** Choose a new password from an emailed link, then sign in with it. */
export function ResetFlow({ token }: { token: string }) {
  const info = useResetInfo(token);
  const reset = useResetPassword(token);
  const passwordId = useId();
  const hintsId = useId();
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);

  if (info.isPending) return <AuthCardSkeleton />;
  if (info.isError) {
    const e = info.error;
    return <ResetUnavailable text={e instanceof ApiError && e.status === 404 ? e.message : errorMessage(e)} />;
  }
  if (reset.isSuccess) {
    return (
      <div className="flex flex-col items-center gap-4 text-center">
        <h1 className="font-display text-2xl text-foreground">Your password is changed</h1>
        <p className="text-sm text-muted-foreground">You were signed out on every device. Sign in with your new password.</p>
        <Link href="/login" className={cn(buttonVariants(), "h-11 w-full")}>
          Sign in
        </Link>
      </div>
    );
  }
  if (reset.isError && reset.error instanceof ApiError && reset.error.code === "RESET_EXPIRED") {
    return <ResetUnavailable text={reset.error.message} />;
  }

  const acceptable = passwordAcceptable(password, info.data.email);
  const submit = () => {
    setError(null);
    if (!acceptable) {
      setError("Choose a password that meets the rules below.");
      return;
    }
    reset.mutate(
      { password },
      {
        onError: (e) => setError(e instanceof ApiError && e.fields?.password ? e.fields.password : errorMessage(e)),
      },
    );
  };

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col items-center gap-1.5 text-center">
        <h1 className="font-display text-2xl text-foreground">Choose a new password</h1>
        <p className="text-sm text-muted-foreground">For {info.data.email}. You will be signed out on every device and can sign in with the new password straight away.</p>
      </div>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (!reset.isPending) submit();
        }}
      >
        <FormField id={passwordId} label="New password" error={error ?? undefined}>
          <PasswordInput
            {...fieldProps(passwordId, error ?? undefined)}
            aria-describedby={hintsId}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="new-password"
            disabled={reset.isPending}
            className="h-11 text-base"
            autoFocus
          />
        </FormField>
        <PasswordHints id={hintsId} password={password} email={info.data.email} />
        <Button type="submit" className="h-11 w-full text-sm" disabled={reset.isPending}>
          {reset.isPending ? "Saving" : "Save new password"}
        </Button>
      </form>
    </div>
  );
}

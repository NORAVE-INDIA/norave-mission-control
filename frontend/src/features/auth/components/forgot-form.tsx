"use client";

import Link from "next/link";
import { useId, useState } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { Turnstile } from "@/components/shared/turnstile";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError } from "@/lib/api/client";

import { useForgotPassword, useTurnstileSiteKey } from "../api/hooks";
import { signInMessage } from "../lib/messages";

const LINK = "inline-flex min-h-11 items-center text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-9";

/** Ask for a link to choose a new password. The answer is the same whether or not the email is on the team. */
export function ForgotForm() {
  const forgot = useForgotPassword();
  const { siteKey, ready } = useTurnstileSiteKey();
  const emailId = useId();
  const [email, setEmail] = useState("");
  const [token, setToken] = useState("");
  const [resetSignal, setResetSignal] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const pending = forgot.isPending;

  if (forgot.isSuccess) {
    return (
      <div className="flex flex-col items-center gap-4 text-center">
        <h1 className="font-display text-2xl text-foreground">Check your email</h1>
        <p className="text-sm text-muted-foreground">
          If {email.trim() || "that email"} belongs to someone on the team, a link to choose a new password is on its way. It works once, for 30 minutes. Look in spam if it has not arrived in a few minutes.
        </p>
        <Link href="/login" className={LINK}>
          Back to sign in
        </Link>
      </div>
    );
  }

  const submit = () => {
    setError(null);
    const value = email.trim();
    if (!/^\S+@\S+\.\S+$/.test(value)) {
      setError("Enter the email you sign in with.");
      return;
    }
    if (!token) {
      setError("Please complete the check and try again.");
      return;
    }
    forgot.mutate(
      { email: value, turnstile_token: token },
      {
        onError: (e) => {
          setResetSignal((n) => n + 1);
          setToken("");
          setError(e instanceof ApiError && e.fields?.email ? e.fields.email : signInMessage(e));
        },
      },
    );
  };

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col items-center gap-1.5 text-center">
        <h1 className="font-display text-2xl text-foreground">Forgot your password?</h1>
        <p className="text-sm text-muted-foreground">Enter the email you sign in with and we will send you a link to choose a new one.</p>
      </div>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (!pending) submit();
        }}
      >
        <FormField id={emailId} label="Email" error={error ?? undefined}>
          <Input
            {...fieldProps(emailId, error ?? undefined)}
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            autoComplete="username"
            autoCapitalize="none"
            spellCheck={false}
            inputMode="email"
            disabled={pending}
            className="h-11 text-base"
            autoFocus
          />
        </FormField>
        {ready ? <Turnstile siteKey={siteKey} resetSignal={resetSignal} onToken={(t) => setToken(t ?? "")} /> : <Skeleton className="mx-auto h-[65px] w-full max-w-[300px]" />}
        <Button type="submit" className="h-11 w-full text-sm" disabled={pending}>
          {pending ? "Sending" : "Send me a link"}
        </Button>
      </form>
      <Link href="/login" className={LINK}>
        Back to sign in
      </Link>
    </div>
  );
}

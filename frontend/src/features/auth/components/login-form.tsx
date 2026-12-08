"use client";

import Link from "next/link";
import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery } from "@tanstack/react-query";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useId, useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { OrRule, PasskeyButton } from "@/components/shared/passkey-button";
import { PasswordInput } from "@/components/shared/password-input";
import { Turnstile } from "@/components/shared/turnstile";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Input } from "@/components/ui/input";
import { ApiError, hardNavigate, safeNext } from "@/lib/api/client";

import { sessionQueryFn, useLogin, usePasskeySignIn, useTurnstileSiteKey } from "../api/hooks";
import { authKeys } from "../api/keys";
import { signInMessage } from "../lib/messages";
import { usePasskeyDevice } from "../lib/passkey";
import { AuthCardSkeleton } from "./auth-card-skeleton";

const schema = z.object({
  email: z.string().trim().min(1, "Enter your email.").pipe(z.email("That does not look like an email address.")),
  password: z.string().min(1, "Enter your password."),
});
type Values = z.infer<typeof schema>;

/** Step one of signing in: email, password and the Cloudflare check. Step two is the code page. Face ID signs in at once. */
export function LoginForm() {
  const router = useRouter();
  const next = safeNext(useSearchParams().get("next"));
  const login = useLogin();
  const withPasskey = usePasskeySignIn();
  const device = usePasskeyDevice();
  const { siteKey, ready } = useTurnstileSiteKey();
  const emailId = useId();
  const passwordId = useId();
  const [token, setToken] = useState<string | null>(null);
  const [checkProblem, setCheckProblem] = useState<string | null>(null);
  const [resetSignal, setResetSignal] = useState(0);
  const [formError, setFormError] = useState<string | null>(null);
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(schema), defaultValues: { email: "", password: "" } });

  // Someone still signed in who lands here (an old tab, Back, a bookmark) goes straight in: a sign in sent alongside a
  // live session would be refused for its missing session check.
  const session = useQuery({ queryKey: authKeys.session(), queryFn: sessionQueryFn, retry: false });
  useEffect(() => {
    if (session.isSuccess) hardNavigate(next);
  }, [session.isSuccess, next]);

  const passkeyBusy = withPasskey.isPending || withPasskey.isSuccess;
  const pending = login.isPending || login.isSuccess || passkeyBusy;

  const onSubmit = (values: Values) => {
    setFormError(null);
    withPasskey.reset();
    if (!token) {
      setFormError("Please complete the check and try again.");
      return;
    }
    login.mutate(
      { email: values.email, password: values.password, turnstile_token: token },
      {
        onSuccess: (res) =>
          res.next === "done" ? hardNavigate(next) : router.push(next === "/" ? "/login/verify" : `/login/verify?next=${encodeURIComponent(next)}`),
        onError: (e) => {
          // A Cloudflare pass can be used once, so every failure starts the check again.
          setResetSignal((n) => n + 1);
          if (e instanceof ApiError && e.code === "VALIDATION" && e.fields) {
            if (e.fields.email) setError("email", { message: e.fields.email });
            if (e.fields.password) setError("password", { message: e.fields.password });
            if (!e.fields.email && !e.fields.password) setFormError(e.message);
            return;
          }
          setFormError(signInMessage(e));
        },
      },
    );
  };

  if (session.isPending || session.isSuccess) return <AuthCardSkeleton />;

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col items-center gap-1.5 text-center">
        <h1 className="font-display text-2xl text-foreground">Sign in</h1>
        <p className="text-sm text-muted-foreground">Welcome back to the house of NORAVÉ. Should you keep a login code, it follows next.</p>
      </div>
      <form noValidate onSubmit={handleSubmit(onSubmit)} className="flex flex-col gap-4">
        <FormField id={emailId} label="Email" error={errors.email?.message}>
          <Input
            {...fieldProps(emailId, errors.email?.message)}
            {...register("email")}
            type="email"
            autoComplete="username"
            autoCapitalize="none"
            spellCheck={false}
            inputMode="email"
            disabled={pending}
            className="h-11 text-base"
            autoFocus
          />
        </FormField>
        <FormField id={passwordId} label="Password" error={errors.password?.message}>
          <PasswordInput
            {...fieldProps(passwordId, errors.password?.message)}
            {...register("password")}
            autoComplete="current-password"
            disabled={pending}
            className="h-11 text-base"
          />
        </FormField>
        <Link href="/login/forgot" className="-mt-2 inline-flex min-h-11 w-fit items-center self-end text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-9">
          Forgot password?
        </Link>
        {ready ? (
          <Turnstile
            siteKey={siteKey}
            resetSignal={resetSignal}
            onToken={(t) => {
              setToken(t);
              if (t) setFormError((m) => (m === "Please complete the check and try again." ? null : m));
            }}
            onUnavailable={() => setCheckProblem("The security check could not load. Check your connection and refresh the page.")}
          />
        ) : (
          <Skeleton className="mx-auto h-[65px] w-full max-w-[300px]" />
        )}
        {checkProblem ? (
          <p role="alert" className="text-center text-xs text-danger">
            {checkProblem}
          </p>
        ) : null}
        {formError ? (
          <p role="alert" className="text-sm text-danger">
            {formError}
          </p>
        ) : null}
        <Button type="submit" className="h-11 w-full text-sm" disabled={pending}>
          {login.isPending || login.isSuccess ? "Signing in" : "Sign in"}
        </Button>
      </form>
      {device?.supported ? (
        <div className="flex flex-col gap-4">
          <OrRule />
          <PasskeyButton
            word={device.word}
            action="Sign in with"
            busy={passkeyBusy}
            disabled={pending}
            onClick={() => {
              setFormError(null);
              withPasskey.mutate(undefined, { onSuccess: () => hardNavigate(next) });
            }}
          />
          {withPasskey.isError ? (
            <p role="alert" className="text-center text-sm text-danger">
              {signInMessage(withPasskey.error)}
            </p>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

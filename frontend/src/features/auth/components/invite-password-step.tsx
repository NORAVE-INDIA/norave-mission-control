"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useId } from "react";
import { useForm, useWatch } from "react-hook-form";
import { z } from "zod";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { PasswordInput } from "@/components/shared/password-input";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useAcceptInvite } from "../api/hooks";
import type { AcceptInviteResult, InviteInfo } from "../api/schemas";
import { passwordAcceptable } from "../lib/password-rules";
import { PasswordHints } from "./password-hints";

type Props = { token: string; invite: InviteInfo; onDone: (result: AcceptInviteResult) => void };

/** Step 1 of 3: a welcome by name and choosing a password. */
export function InvitePasswordStep({ token, invite, onDone }: Props) {
  const accept = useAcceptInvite(token);
  const passwordId = useId();
  const hintsId = useId();
  const emailId = useId();
  const schema = z.object({
    password: z.string().refine((p) => passwordAcceptable(p, invite.email), "Choose a password that meets the rules below."),
  });
  const {
    register,
    handleSubmit,
    setError,
    control,
    formState: { errors },
  } = useForm<z.infer<typeof schema>>({ resolver: zodResolver(schema), defaultValues: { password: "" } });
  const password = useWatch({ control, name: "password" }) ?? "";
  const firstName = invite.full_name.split(" ")[0] ?? invite.full_name;

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col items-center gap-1.5 text-center">
        <p className="tracking-label text-[0.65rem] uppercase text-muted-foreground">Step 1 of 3</p>
        <h1 className="font-display text-2xl text-foreground">Welcome, {firstName}</h1>
        <p className="text-sm text-muted-foreground">You have been invited to NORAVÉ Mission Control. Choose a password to begin.</p>
      </div>
      <form
        noValidate
        className="flex flex-col gap-4"
        onSubmit={handleSubmit((v) =>
          accept.mutate(v, {
            onSuccess: onDone,
            onError: (e) => {
              if (e instanceof ApiError && e.fields?.password) setError("password", { message: e.fields.password });
              else setError("root", { message: errorMessage(e) });
            },
          }),
        )}
      >
        <FormField id={emailId} label="Email">
          <Input id={emailId} value={invite.email} readOnly tabIndex={-1} autoComplete="username" className="h-11 bg-surface text-base" />
        </FormField>
        <FormField id={passwordId} label="Choose a password" error={errors.password?.message}>
          <PasswordInput
            {...fieldProps(passwordId, errors.password?.message, true)}
            aria-describedby={[errors.password ? `${passwordId}-error` : "", hintsId].filter(Boolean).join(" ")}
            {...register("password")}
            autoComplete="new-password"
            disabled={accept.isPending}
            className="h-11 text-base"
            autoFocus
          />
        </FormField>
        <PasswordHints id={hintsId} password={password} email={invite.email} />
        {errors.root ? (
          <p role="alert" className="text-sm text-danger">
            {errors.root.message}
          </p>
        ) : null}
        <Button type="submit" className="h-11 w-full" disabled={accept.isPending}>
          {accept.isPending ? "Saving" : "Continue"}
        </Button>
      </form>
    </div>
  );
}

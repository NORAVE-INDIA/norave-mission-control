"use client";

import Link from "next/link";
import { useState } from "react";

import { Button, buttonVariants } from "@/components/ui/button";
import { ApiError, errorMessage, hardNavigate } from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { useInviteInfo } from "../api/hooks";
import type { Enrol } from "../api/schemas";
import { AuthCardSkeleton } from "./auth-card-skeleton";
import { InviteCodesStep } from "./invite-codes-step";
import { InvitePasswordStep } from "./invite-password-step";
import { InviteScanStep } from "./invite-scan-step";

type Step = { name: "password" } | { name: "scan"; enrol: Enrol } | { name: "codes"; codes: string[] };

/** A friendly page for an invite that cannot be used. */
export function InviteUnavailable({ title, text, retry, signIn = false }: { title: string; text: string; retry?: () => void; signIn?: boolean }) {
  return (
    <div className="flex flex-col items-center gap-4 text-center">
      <h1 className="font-display text-2xl text-foreground">{title}</h1>
      <p className="text-sm text-muted-foreground">{text}</p>
      {signIn ? (
        <Link href="/login" className={cn(buttonVariants(), "h-11 w-full")}>
          Sign in
        </Link>
      ) : null}
      {retry ? (
        <Button type="button" className="h-11 w-full" onClick={retry}>
          Try again
        </Button>
      ) : null}
    </div>
  );
}

/** The three step invite: password, authenticator, recovery codes. */
export function InviteFlow({ token }: { token: string }) {
  const invite = useInviteInfo(token);
  const [step, setStep] = useState<Step>({ name: "password" });

  if (invite.isPending) return <AuthCardSkeleton />;
  if (invite.isError) {
    const e = invite.error;
    if (e instanceof ApiError && e.status === 410) {
      return <InviteUnavailable title="This invite has expired" text="Invites last 7 days. Ask an owner to send you a new link and it will work straight away." />;
    }
    if (e instanceof ApiError && e.code === "INVITE_REPLACED") {
      return <InviteUnavailable title="A newer invitation was sent" text="This link stopped working when a fresh one was sent. Open the most recent email from NORAVÉ and use the button in it." />;
    }
    if (e instanceof ApiError && e.code === "INVITE_USED") {
      return <InviteUnavailable title="This invite was already used" text="Your account is set up. Sign in with your email and password." signIn />;
    }
    if (e instanceof ApiError && e.status === 404) {
      return <InviteUnavailable title="This invite cannot be used" text="The link is not right. Ask an owner to send you a new link." />;
    }
    return <InviteUnavailable title="We could not open your invite" text={errorMessage(e)} retry={() => void invite.refetch()} />;
  }

  if (step.name === "scan") {
    return (
      <InviteScanStep
        token={token}
        enrol={step.enrol}
        onBack={() => setStep({ name: "password" })}
        onDone={(codes) => setStep({ name: "codes", codes })}
        onSkipped={() => hardNavigate("/")}
      />
    );
  }
  if (step.name === "codes") {
    return <InviteCodesStep codes={step.codes} email={invite.data.email} onContinue={() => hardNavigate("/")} />;
  }
  return <InvitePasswordStep token={token} invite={invite.data} onDone={(r) => ("next" in r ? hardNavigate("/") : setStep({ name: "scan", enrol: r }))} />;
}

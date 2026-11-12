"use client";

import { useState } from "react";

import { Button } from "@/components/ui/button";
import { ApiError, errorMessage, hardNavigate } from "@/lib/api/client";

import { useInviteInfo } from "../api/hooks";
import type { Enrol } from "../api/schemas";
import { AuthCardSkeleton } from "./auth-card-skeleton";
import { InviteCodesStep } from "./invite-codes-step";
import { InvitePasswordStep } from "./invite-password-step";
import { InviteScanStep } from "./invite-scan-step";

type Step = { name: "password" } | { name: "scan"; enrol: Enrol } | { name: "codes"; codes: string[] };

/** A friendly page for an invite that cannot be used. */
export function InviteUnavailable({ title, text, retry }: { title: string; text: string; retry?: () => void }) {
  return (
    <div className="flex flex-col gap-4">
      <h1 className="font-display text-2xl text-foreground">{title}</h1>
      <p className="text-sm text-muted-foreground">{text}</p>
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
    if (e instanceof ApiError && e.status === 404) {
      return <InviteUnavailable title="This invite cannot be used" text="The link is not right, or it has already been used. Ask an owner to send you a new link." />;
    }
    return <InviteUnavailable title="We could not open your invite" text={errorMessage(e)} retry={() => void invite.refetch()} />;
  }

  if (step.name === "scan") {
    return <InviteScanStep token={token} enrol={step.enrol} onBack={() => setStep({ name: "password" })} onDone={(codes) => setStep({ name: "codes", codes })} />;
  }
  if (step.name === "codes") {
    return <InviteCodesStep codes={step.codes} email={invite.data.email} onContinue={() => hardNavigate("/")} />;
  }
  return <InvitePasswordStep token={token} invite={invite.data} onDone={(r) => ("next" in r ? hardNavigate("/") : setStep({ name: "scan", enrol: r }))} />;
}

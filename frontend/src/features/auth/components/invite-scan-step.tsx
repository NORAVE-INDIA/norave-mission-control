"use client";

import { ChevronDown } from "lucide-react";
import { useId, useState } from "react";

import { CodeInput } from "@/components/shared/code-input";
import { CopyButton } from "@/components/shared/copy-button";
import { Button } from "@/components/ui/button";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useFinishInvite } from "../api/hooks";
import type { Enrol } from "../api/schemas";

type Props = { token: string; enrol: Enrol; onBack: () => void; onDone: (codes: string[]) => void };

/** Splits a key into groups of four so it is easy to read and type. */
export function groupKey(secret: string): string {
  return secret.replace(/\s+/g, "").replace(/(.{4})/g, "$1 ").trim();
}

/** Step 2 of 3: scan the QR (or type the key) and prove it works with a code. */
export function InviteScanStep({ token, enrol, onBack, onDone }: Props) {
  const finish = useFinishInvite(token);
  const errorId = useId();
  const keyId = useId();
  const [showKey, setShowKey] = useState(false);
  const [failures, setFailures] = useState(0);
  const expired = finish.error instanceof ApiError && finish.error.code === "CHALLENGE_EXPIRED";

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-1.5">
        <p className="tracking-label text-[0.65rem] uppercase text-muted-foreground">Step 2 of 3</p>
        <h1 className="font-display text-2xl text-foreground">Set up your authenticator</h1>
        <p className="text-sm text-muted-foreground">Scan this with an authenticator app such as Google Authenticator, 1Password or Authy, then enter the 6 digit code it shows.</p>
      </div>

      <div className="flex justify-center">
        {/* The QR is a data URL made by our own server, so a plain img is right. */}
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src={enrol.qr_png} alt="QR code for your authenticator app" width={200} height={200} className="size-[200px] bg-qr p-2" />
      </div>

      <div className="flex flex-col gap-2">
        <button
          type="button"
          aria-expanded={showKey}
          aria-controls={keyId}
          onClick={() => setShowKey((v) => !v)}
          className="inline-flex min-h-11 w-fit items-center gap-1 self-center text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline sm:min-h-9"
        >
          Can&apos;t scan? Enter this key
          <ChevronDown aria-hidden className={`size-4 transition-transform motion-reduce:transition-none ${showKey ? "rotate-180" : ""}`} strokeWidth={1.5} />
        </button>
        <div id={keyId} hidden={!showKey} className="flex flex-col items-center gap-2 border border-border bg-surface p-3">
          <code className="break-normal text-balance text-center font-mono text-sm tracking-wider text-foreground">{groupKey(enrol.secret)}</code>
          <CopyButton value={enrol.secret} label="Copy key" />
        </div>
      </div>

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

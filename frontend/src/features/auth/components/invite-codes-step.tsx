"use client";

import { Download } from "lucide-react";
import { useEffect, useId, useState } from "react";

import { CopyButton } from "@/components/shared/copy-button";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";

import { downloadText, recoveryCodesText } from "../lib/recovery-codes";

/** The recovery codes, with copy, download and a required "I have saved these" box. Used on step 3 and on the account page. */
export function RecoveryCodesPanel({ codes, email }: { codes: string[]; email: string }) {
  return (
    <div className="flex flex-col gap-4">
      <ul aria-label="Recovery codes" className="grid grid-cols-2 gap-px border border-border bg-border">
        {codes.map((c) => (
          <li key={c} className="bg-background px-3 py-2.5 text-center font-mono text-sm text-foreground tabular-nums">
            {c}
          </li>
        ))}
      </ul>
      <div className="flex flex-col gap-2 sm:flex-row">
        <CopyButton value={codes.join("\n")} label="Copy codes" className="h-11 flex-1 px-3 sm:h-9" />
        <Button type="button" variant="outline" className="h-11 flex-1 px-3 sm:h-9" onClick={() => downloadText("norave-recovery-codes.txt", recoveryCodesText(codes, email))}>
          <Download aria-hidden strokeWidth={1.5} />
          Download .txt
        </Button>
      </div>
    </div>
  );
}

type Props = { codes: string[]; email: string; onContinue: () => void };

/** Step 3 of 3: save the ten recovery codes. They are shown once. */
export function InviteCodesStep({ codes, email, onContinue }: Props) {
  const [saved, setSaved] = useState(false);
  const checkId = useId();

  // Leaving now would lose the codes for good.
  useEffect(() => {
    const warn = (e: BeforeUnloadEvent) => {
      if (!saved) e.preventDefault();
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [saved]);

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col items-center gap-1.5 text-center">
        <p className="tracking-label text-[0.65rem] uppercase text-muted-foreground">Step 3 of 3</p>
        <h1 className="font-display text-2xl text-foreground">Save your recovery codes</h1>
        <p className="text-sm text-muted-foreground">If you lose your phone, each of these codes lets you in once. They are shown only now, so keep them somewhere safe.</p>
      </div>
      <RecoveryCodesPanel codes={codes} email={email} />
      <div className="flex items-start gap-3">
        <Checkbox id={checkId} checked={saved} onCheckedChange={(v) => setSaved(v === true)} className="mt-0.5" />
        <Label htmlFor={checkId} className="items-start text-sm leading-snug font-normal">
          I have saved these codes
        </Label>
      </div>
      <Button type="button" className="h-11 w-full" disabled={!saved} onClick={onContinue}>
        Go to Mission Control
      </Button>
    </div>
  );
}

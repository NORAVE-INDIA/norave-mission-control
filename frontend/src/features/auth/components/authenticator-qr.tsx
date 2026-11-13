"use client";

import { ChevronDown } from "lucide-react";
import { useId, useState } from "react";

import { CopyButton } from "@/components/shared/copy-button";

import type { Enrol } from "../api/schemas";

/** Splits a key into groups of four so it is easy to read and type. */
export function groupKey(secret: string): string {
  return secret.replace(/\s+/g, "").replace(/(.{4})/g, "$1 ").trim();
}

/** The QR to scan with an authenticator app, and the key to type in by hand when scanning does not work. */
export function AuthenticatorQr({ enrol }: { enrol: Enrol }) {
  const keyId = useId();
  const [showKey, setShowKey] = useState(false);
  return (
    <>
      {/* On a phone the QR cannot be scanned from the same screen, so the authenticator app opens straight from this link. */}
      <a
        href={enrol.otpauth_url}
        className="inline-flex min-h-11 w-full items-center justify-center border border-border px-4 text-sm text-foreground transition-colors hover:bg-surface sm:hidden"
      >
        Add to my authenticator app
      </a>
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
    </>
  );
}

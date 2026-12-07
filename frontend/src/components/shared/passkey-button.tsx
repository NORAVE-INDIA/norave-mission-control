"use client";

import { Fingerprint, KeyRound, ScanFace, type LucideIcon } from "lucide-react";

import { Button } from "@/components/ui/button";

/** Face ID's face, Touch ID's fingerprint, or a key for any other passkey. */
export function passkeyIcon(word: string): LucideIcon {
  return word === "Face ID" ? ScanFace : word === "Touch ID" ? Fingerprint : KeyRound;
}

/** The passkeyIcon drawn in a button. */
export function PasskeyMark({ word }: { word: string }) {
  const props = { "aria-hidden": true, strokeWidth: 1.5 } as const;
  return word === "Face ID" ? <ScanFace {...props} /> : word === "Touch ID" ? <Fingerprint {...props} /> : <KeyRound {...props} />;
}

/** Asks this device for a passkey: "Sign in with Face ID", "Use Touch ID", "Use a passkey". */
export function PasskeyButton({
  word,
  action,
  busy,
  disabled,
  onClick,
}: {
  /** What the device calls it, from usePasskeyDevice. */
  word: string;
  action: "Use" | "Sign in with";
  busy: boolean;
  disabled: boolean;
  onClick: () => void;
}) {
  return (
    <Button type="button" variant="outline" className="h-11 w-full text-sm" disabled={disabled} onClick={onClick}>
      <PasskeyMark word={word} />
      {busy ? `Waiting for ${word}` : `${action} ${word}`}
    </Button>
  );
}

/** A thin rule with a word in the middle, between two ways of doing the same thing. */
export function OrRule({ word = "or" }: { word?: string }) {
  return (
    <div className="flex items-center gap-3 text-xs text-muted-foreground">
      <span aria-hidden className="h-px flex-1 bg-border" />
      {word}
      <span aria-hidden className="h-px flex-1 bg-border" />
    </div>
  );
}

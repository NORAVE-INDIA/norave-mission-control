"use client";

import type { LucideIcon } from "lucide-react";
import { motion, useAnimationControls, useReducedMotion } from "motion/react";
import { useEffect, useId, useState } from "react";

import { CodeInput } from "@/components/shared/code-input";
import { OrRule, PasskeyButton } from "@/components/shared/passkey-button";
import { PasswordInput } from "@/components/shared/password-input";
import { Button } from "@/components/ui/button";
import { usePasskeyChoice } from "@/features/auth/api/hooks";

export type Proof = { code: string } | { password: string } | { passkey: true };

/**
 * The person proves it is them right now (the Connect and Approve pages): Face ID when they have a passkey, the code
 * from their authenticator app, or their password when they have no login code. A wrong try shakes the field (from the
 * OTP card on 21st.dev), never on reduced motion, and clears the code for the next one.
 */
export function FreshProof({
  twoFactorOn,
  busy,
  failures,
  error,
  label,
  action,
  busyWord,
  icon: Icon,
  onProof,
}: {
  twoFactorOn: boolean;
  busy: boolean;
  failures: number;
  error: string | null;
  /** The code field's label, for example "Your code to connect". */
  label: string;
  /** The verb on the button and in the hint, for example "Connect". */
  action: string;
  busyWord: string;
  icon: LucideIcon;
  onProof: (proof: Proof) => void;
}) {
  const [password, setPassword] = useState("");
  const errorId = useId();
  const shake = useAnimationControls();
  const reduce = useReducedMotion();
  const passkey = usePasskeyChoice();

  useEffect(() => {
    if (failures > 0 && !reduce) void shake.start({ x: [0, -8, 8, -6, 6, -3, 3, 0], transition: { duration: 0.42, ease: "easeInOut" } });
  }, [failures, reduce, shake]);

  return (
    <div className="flex flex-col gap-3">
      {passkey ? (
        <div className="flex flex-col gap-4 pb-1">
          {/* The line below says what is happening while busy. */}
          <PasskeyButton word={passkey} action="Use" busy={false} disabled={busy} onClick={() => onProof({ passkey: true })} />
          <OrRule />
        </div>
      ) : null}
      <motion.div animate={shake}>
        {twoFactorOn ? (
          <CodeInput key={failures} label={label} disabled={busy} invalid={!!error} describedBy={error ? errorId : undefined} onComplete={(code) => onProof({ code })} />
        ) : (
          <form
            noValidate
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault();
              if (password && !busy) onProof({ password });
            }}
          >
            <label className="text-sm text-foreground" htmlFor={`${errorId}-pw`}>
              Your password
            </label>
            <PasswordInput
              id={`${errorId}-pw`}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              disabled={busy}
              autoComplete="current-password"
              aria-invalid={!!error}
              aria-describedby={error ? errorId : undefined}
              className="h-11"
            />
            <Button type="submit" className="h-11 w-full" disabled={busy || !password}>
              <Icon aria-hidden strokeWidth={1.5} />
              {busy ? busyWord : action}
            </Button>
          </form>
        )}
      </motion.div>
      <p aria-live="polite" className="min-h-5 text-center text-sm text-muted-foreground">
        {busy
          ? busyWord
          : twoFactorOn
            ? `${passkey ? `Use ${passkey}, or enter` : "Enter"} the code from your authenticator app to ${action.toLowerCase()}.`
            : passkey
              ? `Use ${passkey}, or your password, to confirm it is you.`
              : "You have no login code, so your password confirms it is you."}
      </p>
      {error ? (
        <p id={errorId} role="alert" className="text-center text-sm text-danger">
          {error}
        </p>
      ) : null}
    </div>
  );
}

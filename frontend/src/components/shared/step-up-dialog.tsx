"use client";

import { useId, useState } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

import { CodeInput } from "./code-input";
import { FormField, fieldProps } from "./form-field";
import { FormModal } from "./form-modal";
import { PasswordInput } from "./password-input";

export type StepUpPayload = { code: string } | { recovery_code: string } | { password: string };

type StepUpDialogProps = {
  open: boolean;
  pending: boolean;
  error: string | null;
  /** How many codes were refused so far. The boxes clear each time it grows. */
  failures: number;
  /** The person's login code is off, so their password confirms it is them. */
  withPassword?: boolean;
  onSubmit: (payload: StepUpPayload) => void;
  onCancel: () => void;
};

/** Asks for a fresh 2FA code before a sensitive change. Mount it with a new `key` each time it opens. */
export function StepUpDialog({ open, pending, error, failures, withPassword = false, onSubmit, onCancel }: StepUpDialogProps) {
  const [useRecovery, setUseRecovery] = useState(false);
  const [recovery, setRecovery] = useState("");
  const [password, setPassword] = useState("");
  const errorId = useId();
  const recoveryId = useId();
  const passwordId = useId();

  if (withPassword) {
    return (
      <FormModal
        open={open}
        onOpenChange={(next) => {
          if (!next) onCancel();
        }}
        title="Confirm it is you"
        description="Your login code is off, so enter your password to go on."
        submitLabel="Confirm"
        savingLabel="Checking"
        pending={pending}
        submitDisabled={password === ""}
        onSubmit={() => {
          if (password !== "") onSubmit({ password });
        }}
      >
        <FormField id={passwordId} label="Password" error={error ?? undefined}>
          <PasswordInput
            {...fieldProps(passwordId, error ?? undefined)}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            disabled={pending}
            autoComplete="current-password"
            className="h-11"
            autoFocus
          />
        </FormField>
      </FormModal>
    );
  }

  return (
    <FormModal
      open={open}
      onOpenChange={(next) => {
        if (!next) onCancel();
      }}
      title="Confirm it is you"
      description={useRecovery ? "Enter one of your recovery codes. It can only be used once." : "Enter the 6 digit code from your authenticator app."}
      submitLabel="Confirm"
      savingLabel="Checking"
      pending={pending}
      submitDisabled={!useRecovery || recovery.trim() === ""}
      onSubmit={() => {
        if (useRecovery && recovery.trim() !== "") onSubmit({ recovery_code: recovery.trim() });
      }}
    >
      {useRecovery ? (
        <FormField id={recoveryId} label="Recovery code" error={error ?? undefined}>
          <Input
            {...fieldProps(recoveryId, error ?? undefined)}
            value={recovery}
            onChange={(e) => setRecovery(e.target.value)}
            disabled={pending}
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            placeholder="xxxxx-xxxxx"
            className="h-11 font-mono text-base"
            autoFocus
          />
        </FormField>
      ) : (
        <div className="flex flex-col gap-3">
          <CodeInput
            key={failures}
            label="Authentication code"
            disabled={pending}
            invalid={!!error}
            describedBy={error ? errorId : undefined}
            autoFocus
            onComplete={(code) => onSubmit({ code })}
          />
          {error ? (
            <p id={errorId} role="alert" className="text-center text-sm text-danger">
              {error}
            </p>
          ) : null}
        </div>
      )}
      <Button
        type="button"
        variant="link"
        className="h-auto justify-self-start p-0 text-sm text-muted-foreground"
        disabled={pending}
        onClick={() => setUseRecovery((v) => !v)}
      >
        {useRecovery ? "Use my authenticator app instead" : "Use a recovery code instead"}
      </Button>
    </FormModal>
  );
}

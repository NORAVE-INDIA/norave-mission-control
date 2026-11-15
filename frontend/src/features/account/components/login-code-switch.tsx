"use client";

import { ShieldCheck, ShieldOff } from "lucide-react";
import { useId, useState } from "react";

import { CodeInput } from "@/components/shared/code-input";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { PasswordInput } from "@/components/shared/password-input";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Switch } from "@/components/ui/switch";
import { useLoginCodeOff, useLoginCodeOn, useLoginCodeSetup } from "@/features/auth/api/hooks";
import type { Enrol } from "@/features/auth/api/schemas";
import { AuthenticatorQr } from "@/features/auth/components/authenticator-qr";
import { useSession } from "@/features/auth/components/session-provider";
import { signInMessage } from "@/features/auth/lib/messages";
import { ApiError } from "@/lib/api/client";

import { NewCodesDialog } from "./new-codes-dialog";

/** Plain words for a refused change. Closing the confirm dialog leaves the change undone, so say why. */
export function switchMessage(e: unknown): string {
  if (e instanceof ApiError && e.code === "STEP_UP_REQUIRED") return "Confirm it is you first to change your login code.";
  return signInMessage(e);
}

/** Asks for the password before the login code goes off. A fresh code is asked for too, by the confirm dialog. */
function TurnOffDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const off = useLoginCodeOff();
  const [password, setPassword] = useState("");
  const passwordId = useId();
  const error = off.isError ? switchMessage(off.error) : null;
  const close = () => {
    setPassword("");
    off.reset();
    onClose();
  };
  return (
    <FormModal
      open={open}
      onOpenChange={(next) => {
        if (!next) close();
      }}
      title="Turn off your login code?"
      description="You will sign in with your password alone, and sensitive actions such as showing a Vault key will ask for your password instead of a code. Anyone who learns your password can then get in."
      submitLabel="Turn off"
      savingLabel="Turning off"
      destructive
      pending={off.isPending}
      submitDisabled={password === ""}
      onSubmit={() => {
        if (password !== "") off.mutate({ password }, { onSuccess: close });
      }}
    >
      <FormField id={passwordId} label="Your password" error={error ?? undefined}>
        <PasswordInput
          {...fieldProps(passwordId, error ?? undefined)}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          disabled={off.isPending}
          autoComplete="current-password"
          className="h-11"
          autoFocus
        />
      </FormField>
    </FormModal>
  );
}

/** Scan a new authenticator and prove it with its first code. The new backup codes follow. */
function TurnOnDialog({ enrol, onClose, onDone }: { enrol: Enrol | null; onClose: () => void; onDone: (codes: string[]) => void }) {
  const on = useLoginCodeOn();
  const errorId = useId();
  const [failures, setFailures] = useState(0);
  const busy = on.isPending || on.isSuccess;
  const expired = on.error instanceof ApiError && on.error.code === "CHALLENGE_EXPIRED";
  const close = () => {
    on.reset();
    setFailures(0);
    onClose();
  };
  return (
    <Dialog
      open={enrol !== null}
      onOpenChange={(open, details) => {
        if (open) return;
        if (busy) {
          details.cancel();
          return;
        }
        close();
      }}
    >
      <DialogContent className="sm:max-w-md">
        {enrol ? (
          <>
            <DialogHeader>
              <DialogTitle className="font-display text-lg leading-snug">Turn on your login code</DialogTitle>
              <DialogDescription>Scan this with an authenticator app such as Google Authenticator, 1Password or Authy, then enter the 6 digit code it shows.</DialogDescription>
            </DialogHeader>
            <AuthenticatorQr enrol={enrol} />
            <div className="flex flex-col gap-3">
              <CodeInput
                key={failures}
                autoFocus={failures > 0}
                label="Authentication code"
                disabled={busy || expired}
                invalid={on.isError}
                describedBy={on.isError ? errorId : undefined}
                onComplete={(code) =>
                  on.mutate(
                    { code },
                    {
                      onSuccess: (out) => {
                        setFailures(0);
                        onDone(out.recovery_codes);
                      },
                      onError: () => setFailures((n) => n + 1),
                    },
                  )
                }
              />
              <p aria-live="polite" className="min-h-5 text-center text-sm text-muted-foreground">
                {on.isPending ? "Checking your code" : ""}
              </p>
              {on.isError ? (
                <p id={errorId} role="alert" className="text-center text-sm text-danger">
                  {expired ? "This setup has run out of time. Close it and turn the code on again." : signInMessage(on.error)}
                </p>
              ) : null}
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" className="h-11 px-4 sm:h-9" disabled={busy} onClick={close}>
                Cancel
              </Button>
            </DialogFooter>
          </>
        ) : null}
      </DialogContent>
    </Dialog>
  );
}

/** The login code switch on the account page: off asks for the password, on sets up a new authenticator. */
export function LoginCodeSwitch() {
  const { session } = useSession();
  const on = session.user.two_factor;
  const setup = useLoginCodeSetup();
  const switchId = useId();
  const [turningOff, setTurningOff] = useState(false);
  const [enrol, setEnrol] = useState<Enrol | null>(null);
  const [codes, setCodes] = useState<string[] | null>(null);

  const change = (next: boolean) => {
    if (!next) {
      setTurningOff(true);
      return;
    }
    setup.mutate(undefined, { onSuccess: setEnrol });
  };

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-start justify-between gap-4">
        <div className="flex min-w-0 flex-col gap-1">
          <label htmlFor={switchId} className="flex items-center gap-2 text-sm text-foreground">
            {on ? <ShieldCheck aria-hidden className="size-4 text-success" strokeWidth={1.5} /> : <ShieldOff aria-hidden className="size-4 text-muted-foreground" strokeWidth={1.5} />}
            Ask for a login code
          </label>
          <p id={`${switchId}-state`} className="text-xs text-muted-foreground">
            {on
              ? "On. Signing in and sensitive actions need the 6 digit code from your authenticator app."
              : "Off. You sign in with your password alone, and sensitive actions ask for your password again."}
          </p>
        </div>
        <Switch id={switchId} checked={on} disabled={setup.isPending} onCheckedChange={change} aria-describedby={`${switchId}-state`} />
      </div>
      {setup.isPending ? <p aria-live="polite" className="text-xs text-muted-foreground">Getting a new code ready</p> : null}
      {setup.isError ? (
        <p role="alert" className="text-sm text-danger">
          {switchMessage(setup.error)}
        </p>
      ) : null}
      <TurnOffDialog open={turningOff} onClose={() => setTurningOff(false)} />
      <TurnOnDialog
        enrol={enrol}
        onClose={() => setEnrol(null)}
        onDone={(c) => {
          setEnrol(null);
          setCodes(c);
        }}
      />
      <NewCodesDialog codes={codes} email={session.user.email} onClose={() => setCodes(null)} />
    </div>
  );
}

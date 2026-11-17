"use client";

import { Check, LockKeyhole } from "lucide-react";
import { useId, useState } from "react";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { PasswordInput } from "@/components/shared/password-input";
import { Button } from "@/components/ui/button";
import { useChangePassword } from "@/features/auth/api/hooks";
import { PasswordHints } from "@/features/auth/components/password-hints";
import { useSession } from "@/features/auth/components/session-provider";
import { signInMessage } from "@/features/auth/lib/messages";
import { passwordAcceptable } from "@/features/auth/lib/password-rules";
import { ApiError } from "@/lib/api/client";

/** Plain words for what happened to the other devices. */
export function signedOutNote(ended: number): string {
  if (ended === 0) return "Your password is changed.";
  if (ended === 1) return "Your password is changed, and 1 other device was signed out.";
  return `Your password is changed, and ${ended} other devices were signed out.`;
}

/** The form in the dialog: current password, then the new one with the rules ticking off as you type. */
function ChangePasswordDialog({ open, onClose, onDone }: { open: boolean; onClose: () => void; onDone: (ended: number) => void }) {
  const { session } = useSession();
  const email = session.user.email;
  const change = useChangePassword();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [nextError, setNextError] = useState<string | null>(null);
  const currentId = useId();
  const nextId = useId();
  const hintsId = useId();

  const failure = change.isError ? change.error : null;
  const fieldText = failure instanceof ApiError ? failure.fields?.new_password : undefined;
  const currentError = failure && !fieldText ? signInMessage(failure) : undefined;
  const newError = nextError ?? fieldText;

  const close = () => {
    setCurrent("");
    setNext("");
    setNextError(null);
    change.reset();
    onClose();
  };
  const submit = () => {
    setNextError(null);
    change.reset();
    if (!passwordAcceptable(next, email)) {
      setNextError("Choose a password that meets the rules below.");
      return;
    }
    change.mutate(
      { current_password: current, new_password: next },
      {
        onSuccess: (out) => {
          close();
          onDone(out.sessions_ended);
        },
      },
    );
  };

  return (
    <FormModal
      open={open}
      onOpenChange={(o) => {
        if (!o && !change.isPending) close();
      }}
      title="Change your password"
      description="You stay signed in here. Every other device is signed out and needs the new password."
      submitLabel="Change password"
      savingLabel="Changing"
      pending={change.isPending}
      submitDisabled={current === "" || next === ""}
      onSubmit={() => {
        if (!change.isPending && current !== "" && next !== "") submit();
      }}
    >
      <FormField id={currentId} label="Current password" error={currentError}>
        <PasswordInput
          {...fieldProps(currentId, currentError)}
          value={current}
          onChange={(e) => setCurrent(e.target.value)}
          disabled={change.isPending}
          autoComplete="current-password"
          className="h-11"
          autoFocus
        />
      </FormField>
      <FormField id={nextId} label="New password" error={newError}>
        <PasswordInput
          {...fieldProps(nextId, newError)}
          aria-describedby={newError ? `${nextId}-error ${hintsId}` : hintsId}
          value={next}
          onChange={(e) => setNext(e.target.value)}
          disabled={change.isPending}
          autoComplete="new-password"
          className="h-11"
        />
      </FormField>
      <PasswordHints id={hintsId} password={next} email={email} />
    </FormModal>
  );
}

/** The password part of the account page: a button that opens the form, and a note once it is done. */
export function ChangePassword() {
  const [open, setOpen] = useState(false);
  const [done, setDone] = useState<number | null>(null);
  return (
    <div className="flex flex-col gap-2">
      <h3 className="text-sm font-medium text-foreground">Password</h3>
      <p className="text-xs text-muted-foreground">Change it any time. You will need your current password.</p>
      <Button
        variant="outline"
        className="mt-1 h-11 w-full px-4 sm:h-9 sm:w-fit"
        onClick={() => {
          setDone(null);
          setOpen(true);
        }}
      >
        <LockKeyhole aria-hidden strokeWidth={1.5} />
        Change password
      </Button>
      <p aria-live="polite" className="min-h-5 text-xs text-foreground">
        {done !== null ? (
          <span className="inline-flex items-center gap-1.5">
            <Check aria-hidden className="size-3.5 text-success" strokeWidth={2} />
            {signedOutNote(done)}
          </span>
        ) : null}
      </p>
      <ChangePasswordDialog open={open} onClose={() => setOpen(false)} onDone={setDone} />
    </div>
  );
}

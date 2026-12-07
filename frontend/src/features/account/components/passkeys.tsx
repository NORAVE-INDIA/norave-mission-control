"use client";

import { KeyRound, ScanFace, Trash2 } from "lucide-react";
import { memo, useState } from "react";

import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { EmptyState } from "@/components/shared/empty-state";
import { Panel } from "@/components/shared/panel";
import { PasskeyMark, passkeyIcon } from "@/components/shared/passkey-button";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { useAddPasskey, usePasskeys, useRemovePasskey } from "@/features/auth/api/hooks";
import type { Passkey } from "@/features/auth/api/schemas";
import { signInMessage } from "@/features/auth/lib/messages";
import { usePasskeyDevice } from "@/features/auth/lib/passkey";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatDateIst, formatStamp } from "@/lib/format";

import { describeDevice } from "../lib/device";

/** The most passkeys one person keeps; the server refuses more. */
const MAX_PASSKEYS = 10;

/** Adding and removing ask for a fresh confirmation; closing that dialog says so, other problems keep their words. */
function changeMessage(e: unknown, what: string): string {
  return e instanceof ApiError && e.code === "STEP_UP_REQUIRED" ? `Confirm it is you first to ${what}.` : signInMessage(e);
}

const PasskeyRow = memo(function PasskeyRow({ passkey, onRemove }: { passkey: Passkey; onRemove: (p: Passkey) => void }) {
  return (
    <li className="flex items-start gap-3 px-4 py-4 sm:px-5">
      <KeyRound aria-hidden className="mt-0.5 size-5 shrink-0 text-muted-foreground" strokeWidth={1.25} />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <p className="text-sm font-medium break-words text-foreground">{passkey.name}</p>
        <p className="text-xs text-muted-foreground">
          Added {formatDateIst(new Date(passkey.created_at))},{" "}
          {passkey.last_used_at ? <span className="whitespace-nowrap">last used {formatStamp(passkey.last_used_at)}</span> : "not used yet"}
        </p>
      </div>
      <Button variant="outline" className="h-11 shrink-0 px-3 sm:h-9" aria-label={`Remove ${passkey.name}`} onClick={() => onRemove(passkey)}>
        <Trash2 aria-hidden strokeWidth={1.5} />
        Remove
      </Button>
    </li>
  );
});

/** Your passkeys: Face ID or Touch ID signs you in and confirms steps, with nothing to type. */
export function Passkeys() {
  const device = usePasskeyDevice();
  const list = usePasskeys();
  const add = useAddPasskey();
  const remove = useRemovePasskey();
  const [gone, setGone] = useState<Passkey | null>(null);
  const items = list.data?.items ?? [];
  const word = device?.word ?? "a passkey";
  const canAdd = !!device?.supported && list.isSuccess && items.length < MAX_PASSKEYS;

  return (
    <Panel
      title="Face ID and passkeys"
      icon={ScanFace}
      description="Sign in and confirm steps with Face ID or Touch ID, with no password or code to type."
      className="[&>div]:p-0"
      action={
        canAdd ? (
          <Button variant="outline" className="h-11 px-3 sm:h-9" disabled={add.isPending} onClick={() => add.mutate(describeDevice(navigator.userAgent))}>
            <PasskeyMark word={word} />
            {add.isPending ? "Adding" : `Add ${word}`}
          </Button>
        ) : undefined
      }
    >
      {add.isError ? (
        <p role="alert" className="border-b border-border px-4 py-3 text-sm text-danger sm:px-5">
          {changeMessage(add.error, "add a passkey")}
        </p>
      ) : null}

      {list.isPending ? (
        <div aria-busy aria-label="Loading" className="flex flex-col gap-5 p-4 sm:p-5">
          {[0, 1].map((i) => (
            <div key={i} className="flex flex-col gap-2">
              <Skeleton className={`h-4 ${skeletonWidth(i)}`} />
              <Skeleton className={`h-3 ${skeletonWidth(i + 3)}`} />
            </div>
          ))}
        </div>
      ) : list.isError ? (
        <EmptyState
          icon={KeyRound}
          title="Your passkeys did not load"
          text={errorMessage(list.error)}
          action={
            <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void list.refetch()}>
              Try again
            </Button>
          }
        />
      ) : items.length === 0 ? (
        <EmptyState
          icon={passkeyIcon(word)}
          title="No passkeys yet"
          text={
            device?.supported
              ? `Add ${word} to sign in without your password or code. Both keep working too.`
              : "This browser cannot add passkeys. Open Mission Control in Safari or Chrome on your phone or computer to add one."
          }
        />
      ) : (
        <>
          <ul aria-label="Passkeys" className="divide-y divide-border">
            {items.map((p) => (
              <PasskeyRow key={p.id} passkey={p} onRemove={setGone} />
            ))}
          </ul>
          {items.length >= MAX_PASSKEYS ? (
            <p className="border-t border-border px-4 py-3 text-xs text-muted-foreground sm:px-5">You have {MAX_PASSKEYS} passkeys, the most you can keep. Remove one to add another.</p>
          ) : device && !device.supported ? (
            <p className="border-t border-border px-4 py-3 text-xs text-muted-foreground sm:px-5">This browser cannot add passkeys. Use Safari or Chrome on your phone or computer.</p>
          ) : null}
        </>
      )}

      <ConfirmDialog
        open={gone !== null}
        onOpenChange={(open) => {
          if (!open) {
            setGone(null);
            remove.reset();
          }
        }}
        title="Remove this passkey?"
        description={gone ? `${gone.name} will no longer sign you in or confirm steps. Your password still works, and you can add it again any time.` : ""}
        confirmLabel="Remove"
        pendingLabel="Removing"
        destructive
        pending={remove.isPending}
        error={remove.isError ? changeMessage(remove.error, "remove a passkey") : null}
        onConfirm={() => gone && remove.mutate(gone.id, { onSuccess: () => setGone(null) })}
      />
    </Panel>
  );
}

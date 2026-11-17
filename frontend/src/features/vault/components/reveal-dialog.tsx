"use client";

import { ShieldCheck } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useRevealVaultItem } from "../api/hooks";
import type { Revealed, VaultItem } from "../api/schemas";
import { REVEAL_SECONDS, RevealedValue } from "./revealed-value";

type Props = { item: Pick<VaultItem, "id" | "name">; onClose: () => void };

/** Plain words for a reveal that did not work. */
export function revealMessage(e: unknown): string {
  if (e instanceof ApiError && e.status === 429) return "That is a lot of reveals in an hour. Please wait a while and try again.";
  if (e instanceof ApiError && e.code === "STEP_UP_REQUIRED") return "A fresh code is needed to show this value.";
  return errorMessage(e);
}

/**
 * Asks the API for the value (a fresh 2FA code first, through the shared dialog), shows it for
 * 30 seconds, then hides it. The value lives only in this component's state: closing the dialog
 * unmounts it and the value is gone. Mount it only while open.
 */
export function RevealDialog({ item, onClose }: Props) {
  const reveal = useRevealVaultItem();
  const { mutateAsync, reset } = reveal;
  const [revealed, setRevealed] = useState<Revealed | null>(null);
  const [expired, setExpired] = useState(false);
  const started = useRef(false);
  const alive = useRef(true);
  const againRef = useRef<HTMLButtonElement>(null);

  const run = useCallback(() => {
    setExpired(false);
    mutateAsync(item.id)
      .then((out) => {
        // The cache keeps nothing: the value goes to this component's state only.
        reset();
        if (alive.current) setRevealed(out);
      })
      .catch(() => undefined);
  }, [item.id, mutateAsync, reset]);

  useEffect(() => {
    alive.current = true;
    if (!started.current) {
      started.current = true;
      run();
    }
    return () => {
      alive.current = false;
      reset();
    };
  }, [run, reset]);

  const hide = useCallback(() => {
    setRevealed(null);
    setExpired(true);
  }, []);

  // When the value hides, the Hide now button is gone, so focus moves to Reveal again, never lost.
  useEffect(() => {
    if (expired) againRef.current?.focus();
  }, [expired]);

  const failed = reveal.isError && !revealed;
  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
    >
      <DialogContent className="sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="font-display text-lg leading-snug break-words">{item.name}</DialogTitle>
          <DialogDescription>
            {revealed ? `Copy it now. It hides by itself after ${REVEAL_SECONDS} seconds.` : "Showing a value needs a fresh code, and it is written to the audit log."}
          </DialogDescription>
        </DialogHeader>

        {revealed ? (
          <RevealedValue revealed={revealed} onHide={hide} />
        ) : failed ? (
          <p role="alert" className="text-sm text-danger">
            {revealMessage(reveal.error)}
          </p>
        ) : expired ? (
          <div className="flex items-start gap-3 border border-border bg-surface px-3 py-3 text-sm text-foreground">
            <ShieldCheck aria-hidden strokeWidth={1.5} className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
            <p role="status">The value is hidden again.</p>
          </div>
        ) : (
          <div aria-busy="true" className="flex flex-col gap-2">
            <span className="sr-only" role="status">
              Waiting for confirmation
            </span>
            <Skeleton className="h-3 w-12" />
            <Skeleton className="h-12 w-full" />
            <Skeleton className="h-3 w-40" />
          </div>
        )}

        <DialogFooter>
          {failed || expired ? (
            <Button ref={againRef} type="button" variant="outline" className="h-11 px-4 sm:h-9" onClick={run}>
              {failed ? "Try again" : "Reveal again"}
            </Button>
          ) : null}
          <Button type="button" variant={revealed ? "ghost" : "default"} className="h-11 px-4 sm:h-9" onClick={onClose}>
            Close
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
